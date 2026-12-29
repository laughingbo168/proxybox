package proxy

import (
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

// startUDPEcho 启动一个本地 UDP echo 服务器，返回其地址与关闭函数。
func startUDPEcho(t *testing.T) (*net.UDPAddr, func()) {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("启动 UDP echo 失败: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, addr, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			conn.WriteToUDP(buf[:n], addr)
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr), func() {
		conn.Close()
		<-done
	}
}

// startProxy 启动一个监听随机端口的代理服务器，返回其 TCP 地址与关闭函数。
func startProxy(t *testing.T) (*net.TCPAddr, func()) {
	t.Helper()
	srv := NewServer(&Config{Listen: "127.0.0.1:0", DialTimeout: 5 * time.Second})
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	var ln net.Listener
	for i := 0; i < 200; i++ {
		if srv.listener != nil {
			ln = srv.listener
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if ln == nil {
		t.Fatal("代理监听未建立")
	}
	return ln.Addr().(*net.TCPAddr), func() {
		srv.Shutdown()
		select {
		case <-errCh:
		case <-time.After(time.Second):
		}
	}
}

// socks5UDPNegotiate 完成握手 + UDP ASSOCIATE 协商，返回中继 UDP 地址与控制连接。
func socks5UDPNegotiate(t *testing.T, proxyAddr string) (*net.UDPAddr, net.Conn) {
	t.Helper()
	conn, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		t.Fatalf("连接代理失败: %v", err)
	}

	// 握手：无认证
	conn.Write([]byte{0x05, 0x01, 0x00})
	resp := make([]byte, 2)
	if _, err := io.ReadFull(conn, resp); err != nil {
		t.Fatalf("读握手响应失败: %v", err)
	}
	if resp[0] != 0x05 || resp[1] != 0x00 {
		t.Fatalf("握手异常: %v", resp)
	}

	// UDP ASSOCIATE 请求，DST.ADDR = 0.0.0.0:0
	conn.Write([]byte{0x05, socks5CmdUDPAssociate, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	head := make([]byte, 4)
	if _, err := io.ReadFull(conn, head); err != nil {
		t.Fatalf("读 UDP ASSOCIATE 响应头失败: %v", err)
	}
	if head[0] != 0x05 || head[1] != socks5RepSuccess {
		t.Fatalf("UDP ASSOCIATE 失败: %v", head)
	}
	bnd := make([]byte, 6)
	if _, err := io.ReadFull(conn, bnd); err != nil {
		t.Fatalf("读 BND 地址失败: %v", err)
	}
	bndAddr := &net.UDPAddr{IP: net.IP(bnd[:4]), Port: int(binary.BigEndian.Uint16(bnd[4:6]))}
	return bndAddr, conn
}

// sendUDP 通过中继发送一个 SOCKS5 UDP 封装包，返回解封装后的响应数据。
func sendUDP(t *testing.T, bndAddr *net.UDPAddr, atyp byte, host []byte, port uint16, data []byte) []byte {
	t.Helper()
	udpConn, err := net.DialUDP("udp", nil, bndAddr)
	if err != nil {
		t.Fatalf("连接中继 UDP 失败: %v", err)
	}
	defer udpConn.Close()

	pkt := []byte{0, 0, 0, atyp}
	pkt = append(pkt, host...)
	pkt = binary.BigEndian.AppendUint16(pkt, port)
	pkt = append(pkt, data...)
	if _, err := udpConn.Write(pkt); err != nil {
		t.Fatalf("发送 UDP 包失败: %v", err)
	}

	udpConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 4096)
	n, err := udpConn.Read(buf)
	if err != nil {
		t.Fatalf("读 UDP 响应失败: %v", err)
	}
	// 响应头：RSV(2) FRAG(1) ATYP(1) 后为来源地址
	return buf[:n]
}

func TestUDPAssociateIPv4(t *testing.T) {
	echoAddr, stopEcho := startUDPEcho(t)
	defer stopEcho()
	proxyAddr, stopProxy := startProxy(t)
	defer stopProxy()

	bndAddr, conn := socks5UDPNegotiate(t, proxyAddr.String())
	defer conn.Close()

	resp := sendUDP(t, bndAddr, socks5AtypIPv4, []byte{127, 0, 0, 1}, uint16(echoAddr.Port), []byte("hello"))
	// 跳过 10 字节头，取数据部分
	if len(resp) < 10 {
		t.Fatalf("响应过短: %v", resp)
	}
	if got := string(resp[10:]); got != "hello" {
		t.Fatalf("回显数据不匹配，期望 hello，得到 %q", got)
	}
}

func TestUDPAssociateDomain(t *testing.T) {
	echoAddr, stopEcho := startUDPEcho(t)
	defer stopEcho()
	proxyAddr, stopProxy := startProxy(t)
	defer stopProxy()

	bndAddr, conn := socks5UDPNegotiate(t, proxyAddr.String())
	defer conn.Close()

	// 域名目标 "localhost"，由代理侧解析
	host := append([]byte{byte(len("localhost"))}, []byte("localhost")...)
	resp := sendUDP(t, bndAddr, socks5AtypDomain, host, uint16(echoAddr.Port), []byte("hi"))
	if len(resp) < 10 {
		t.Fatalf("响应过短: %v", resp)
	}
	if got := string(resp[10:]); got != "hi" {
		t.Fatalf("回显数据不匹配，期望 hi，得到 %q", got)
	}
}
