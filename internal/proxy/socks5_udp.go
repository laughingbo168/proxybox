package proxy

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"
)

// udpSessionTimeout 是单个 UDP 会话（目标 socket）的空闲超时。
const udpSessionTimeout = 60 * time.Second

// socks5UDPAssociate 处理 UDP ASSOCIATE 命令（RFC 1928 第 6 节）。
// 协商返回服务器分配的 UDP 中继地址，之后客户端用 UDP 数据报承载流量；
// 控制连接保持打开直到客户端关闭，期间 UDP 中继在后台运行。
func (s *Server) socks5UDPAssociate(conn net.Conn, br *bufio.Reader, _ string, _ uint16) {
	clientIP := clientAddrIP(conn.RemoteAddr())
	if clientIP == nil {
		s.socks5Reply(conn, socks5RepGeneralFailure, nil, 0)
		return
	}

	// 面向客户端的 UDP socket，绑定到 TCP 连接的本机地址，端口按配置范围分配。
	var localIP net.IP
	if tcpAddr, ok := conn.LocalAddr().(*net.TCPAddr); ok {
		localIP = tcpAddr.IP
	}
	udpConn, err := s.listenUDP(localIP)
	if err != nil {
		s.socks5Reply(conn, socks5RepGeneralFailure, nil, 0)
		return
	}

	udpAddr := udpConn.LocalAddr().(*net.UDPAddr)
	if err := s.socks5Reply(conn, socks5RepSuccess, udpAddr.IP, uint16(udpAddr.Port)); err != nil {
		udpConn.Close()
		return
	}

	rel := newUDPRelay(udpConn, clientIP)
	defer rel.Close()

	// 控制连接保持打开：阻塞读直到客户端关闭。
	io.Copy(io.Discard, br)
}

// listenUDP 创建面向客户端的 UDP 中继 socket。
// 未配置端口范围时随机分配；否则从范围内顺序找一个可用端口。
func (s *Server) listenUDP(localIP net.IP) (*net.UDPConn, error) {
	if s.cfg.UDPPortMin == 0 {
		return net.ListenUDP("udp", &net.UDPAddr{IP: localIP, Port: 0})
	}
	var lastErr error
	for port := s.cfg.UDPPortMin; ; port++ {
		c, err := net.ListenUDP("udp", &net.UDPAddr{IP: localIP, Port: int(port)})
		if err == nil {
			return c, nil
		}
		lastErr = err
		if port == s.cfg.UDPPortMax {
			break
		}
	}
	return nil, fmt.Errorf("UDP 端口范围 %d-%d 无可用端口: %w", s.cfg.UDPPortMin, s.cfg.UDPPortMax, lastErr)
}

// clientAddrIP 提取 TCP 连接的源 IP，用于过滤 UDP 数据报来源。
func clientAddrIP(addr net.Addr) net.IP {
	if tcpAddr, ok := addr.(*net.TCPAddr); ok {
		return tcpAddr.IP
	}
	return nil
}

// udpRelay 负责一个 UDP ASSOCIATE 会话的中继：
// 读取客户端 UDP 数据报，解封装后转发到目标；再把目标响应封装回发客户端。
type udpRelay struct {
	udpConn  *net.UDPConn
	clientIP net.IP

	mu       sync.Mutex
	sessions map[string]*udpSession
	closed   bool
}

// udpSession 对应一个目标地址的 UDP 转发会话。
type udpSession struct {
	key        string
	target     *net.UDPConn // 已连接到目标的 UDP socket
	clientAddr *net.UDPAddr // 客户端 UDP 源地址（响应回发目标）
}

func newUDPRelay(udpConn *net.UDPConn, clientIP net.IP) *udpRelay {
	r := &udpRelay{
		udpConn:  udpConn,
		clientIP: clientIP,
		sessions: make(map[string]*udpSession),
	}
	go r.serve()
	return r
}

// serve 循环读取客户端发来的 UDP 数据报。
func (r *udpRelay) serve() {
	buf := make([]byte, 64*1024)
	for {
		n, src, err := r.udpConn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		// 只接受来自同一客户端 IP 的数据报，防止他人滥用中继端口。
		if !src.IP.Equal(r.clientIP) {
			continue
		}
		pkt := make([]byte, n)
		copy(pkt, buf[:n])
		r.handlePacket(pkt, src)
	}
}

// handlePacket 解析 SOCKS5 UDP 封装头，并把数据转发到目标。
func (r *udpRelay) handlePacket(pkt []byte, src *net.UDPAddr) {
	if len(pkt) < 4 {
		return
	}
	// RSV(2) 必须为 0，FRAG(1) 必须为 0（不支持分片）。
	if pkt[0] != 0 || pkt[1] != 0 || pkt[2] != 0 {
		return
	}
	host, port, data, err := parseUDPAddr(pkt[3], pkt[4:])
	if err != nil {
		return
	}

	raddr, err := net.ResolveUDPAddr("udp", net.JoinHostPort(host, strconv.Itoa(int(port))))
	if err != nil {
		return
	}

	sess := r.getSession(raddr, src)
	if sess == nil {
		return
	}
	sess.target.Write(data)
}

// getSession 返回目标地址对应的会话，不存在则创建并启动读取 goroutine。
func (r *udpRelay) getSession(raddr *net.UDPAddr, clientAddr *net.UDPAddr) *udpSession {
	key := raddr.String()

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	if sess, ok := r.sessions[key]; ok {
		sess.clientAddr = clientAddr
		r.mu.Unlock()
		return sess
	}
	r.mu.Unlock()

	// 在锁外建立连接，避免阻塞中继的其它操作。
	target, err := net.DialUDP("udp", nil, raddr)
	if err != nil {
		return nil
	}
	sess := &udpSession{key: key, target: target, clientAddr: clientAddr}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		target.Close()
		return nil
	}
	if existing, ok := r.sessions[key]; ok {
		r.mu.Unlock()
		target.Close()
		existing.clientAddr = clientAddr
		return existing
	}
	r.sessions[key] = sess
	r.mu.Unlock()

	go r.readTarget(sess)
	return sess
}

// readTarget 读取目标响应，封装后回发客户端。
func (r *udpRelay) readTarget(sess *udpSession) {
	buf := make([]byte, 64*1024)
	for {
		sess.target.SetReadDeadline(time.Now().Add(udpSessionTimeout))
		n, err := sess.target.Read(buf)
		if err != nil {
			r.removeSession(sess)
			return
		}

		r.mu.Lock()
		clientAddr := sess.clientAddr
		r.mu.Unlock()

		pkt := encodeUDPPacket(sess.target.RemoteAddr().(*net.UDPAddr), buf[:n])
		r.udpConn.WriteToUDP(pkt, clientAddr)
	}
}

// removeSession 移除并关闭指定会话。
func (r *udpRelay) removeSession(sess *udpSession) {
	r.mu.Lock()
	if cur, ok := r.sessions[sess.key]; ok && cur == sess {
		delete(r.sessions, sess.key)
	}
	r.mu.Unlock()
	sess.target.Close()
}

// Close 关闭中继及其所有会话。
func (r *udpRelay) Close() {
	r.mu.Lock()
	r.closed = true
	for _, sess := range r.sessions {
		sess.target.Close()
	}
	r.sessions = make(map[string]*udpSession)
	r.mu.Unlock()
	r.udpConn.Close()
}

// parseUDPAddr 解析 SOCKS5 UDP 封装头中的目标地址，返回主机、端口与剩余数据。
func parseUDPAddr(atyp byte, b []byte) (host string, port uint16, data []byte, err error) {
	switch atyp {
	case socks5AtypIPv4:
		if len(b) < 6 {
			return "", 0, nil, fmt.Errorf("UDP 地址过短")
		}
		host = net.IP(b[:4]).String()
		port = binary.BigEndian.Uint16(b[4:6])
		data = b[6:]
	case socks5AtypIPv6:
		if len(b) < 18 {
			return "", 0, nil, fmt.Errorf("UDP 地址过短")
		}
		host = net.IP(b[:16]).String()
		port = binary.BigEndian.Uint16(b[16:18])
		data = b[18:]
	case socks5AtypDomain:
		if len(b) < 1 {
			return "", 0, nil, fmt.Errorf("UDP 地址过短")
		}
		l := int(b[0])
		if len(b) < 1+l+2 {
			return "", 0, nil, fmt.Errorf("UDP 地址过短")
		}
		host = string(b[1 : 1+l])
		port = binary.BigEndian.Uint16(b[1+l : 3+l])
		data = b[3+l:]
	default:
		return "", 0, nil, fmt.Errorf("不支持的地址类型: %d", atyp)
	}
	return host, port, data, nil
}

// encodeUDPPacket 生成 SOCKS5 UDP 响应头（来源地址 + 数据）。
func encodeUDPPacket(src *net.UDPAddr, data []byte) []byte {
	pkt := make([]byte, 0, 4+len(src.IP)+2+len(data))
	pkt = append(pkt, 0, 0, 0) // RSV(2) + FRAG(1)
	if ip4 := src.IP.To4(); ip4 != nil {
		pkt = append(pkt, socks5AtypIPv4)
		pkt = append(pkt, ip4...)
	} else {
		pkt = append(pkt, socks5AtypIPv6)
		pkt = append(pkt, src.IP.To16()...)
	}
	pkt = binary.BigEndian.AppendUint16(pkt, uint16(src.Port))
	return append(pkt, data...)
}
