package proxy

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"time"
)

// SOCKS5（RFC 1928）相关常量。
const (
	socks5Version      = 0x05
	socks5NoAuth       = 0x00
	socks5UserPass     = 0x02
	socks5NoAcceptable = 0xFF

	socks5CmdConnect      = 0x01
	socks5CmdUDPAssociate = 0x03

	socks5AtypIPv4   = 0x01
	socks5AtypDomain = 0x03
	socks5AtypIPv6   = 0x04

	socks5RepSuccess          = 0x00
	socks5RepGeneralFailure   = 0x01
	socks5RepHostUnreachable  = 0x04
	socks5RepConnRefused      = 0x05
	socks5RepCmdNotSupported  = 0x07
	socks5RepAddrNotSupported = 0x08
)

// handleSOCKS5 处理 SOCKS5 协议：握手、认证、请求、隧道。
func (s *Server) handleSOCKS5(conn net.Conn, br *bufio.Reader) {
	if err := s.socks5Handshake(conn, br); err != nil {
		return
	}

	// 读请求头：VER CMD RSV ATYP
	header := make([]byte, 4)
	if _, err := io.ReadFull(br, header); err != nil {
		return
	}
	if header[0] != socks5Version {
		return
	}
	cmd := header[1]
	atyp := header[3]

	host, err := readSOCKS5Addr(br, atyp)
	if err != nil {
		s.socks5Reply(conn, socks5RepAddrNotSupported, nil, 0)
		return
	}
	var portBytes [2]byte
	if _, err := io.ReadFull(br, portBytes[:]); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(portBytes[:])

	switch cmd {
	case socks5CmdConnect:
		s.socks5Connect(conn, br, host, port)
	case socks5CmdUDPAssociate:
		s.socks5UDPAssociate(conn, br, host, port)
	default:
		s.socks5Reply(conn, socks5RepCmdNotSupported, nil, 0)
	}
}

// socks5Handshake 完成握手与方法协商，必要时做用户名密码认证（RFC 1929）。
func (s *Server) socks5Handshake(conn net.Conn, br *bufio.Reader) error {
	header := make([]byte, 2)
	if _, err := io.ReadFull(br, header); err != nil {
		return err
	}
	if header[0] != socks5Version {
		return fmt.Errorf("非 SOCKS5 版本: %d", header[0])
	}
	methods := make([]byte, int(header[1]))
	if _, err := io.ReadFull(br, methods); err != nil {
		return err
	}

	// 选定方法：开启认证则要求用户名密码，否则无认证
	method := byte(socks5NoAuth)
	if s.cfg.AuthEnabled() {
		method = socks5UserPass
	}
	supported := false
	for _, m := range methods {
		if m == method {
			supported = true
			break
		}
	}
	if !supported {
		conn.Write([]byte{socks5Version, socks5NoAcceptable})
		return fmt.Errorf("客户端不支持认证方法")
	}
	if _, err := conn.Write([]byte{socks5Version, method}); err != nil {
		return err
	}

	if method == socks5UserPass {
		return s.socks5AuthUserPass(conn, br)
	}
	return nil
}

// socks5AuthUserPass 完成用户名密码子协商（RFC 1929）。
func (s *Server) socks5AuthUserPass(conn net.Conn, br *bufio.Reader) error {
	ver, err := br.ReadByte()
	if err != nil {
		return err
	}
	if ver != 0x01 {
		return fmt.Errorf("认证版本错误: %d", ver)
	}
	uname, err := readLengthPrefixed(br)
	if err != nil {
		return err
	}
	passwd, err := readLengthPrefixed(br)
	if err != nil {
		return err
	}

	if s.cfg.checkUserPass(string(uname), string(passwd)) {
		conn.Write([]byte{0x01, 0x00})
		return nil
	}
	time.Sleep(authFailDelay)
	conn.Write([]byte{0x01, 0x01})
	return fmt.Errorf("SOCKS5 认证失败")
}

// socks5Connect 处理 CONNECT 命令，建立到目标的隧道。
func (s *Server) socks5Connect(conn net.Conn, br *bufio.Reader, host string, port uint16) {
	dst := net.JoinHostPort(host, strconv.Itoa(int(port)))

	target, err := net.DialTimeout("tcp", dst, s.cfg.DialTimeout)
	if err != nil {
		if !s.cfg.Quiet {
			log.Printf("SOCKS5 连接目标失败 %s <- %s: %v", dst, conn.RemoteAddr(), err)
		}
		s.socks5Reply(conn, socks5RepHostUnreachable, nil, 0)
		return
	}

	if err := s.socks5Reply(conn, socks5RepSuccess, nil, 0); err != nil {
		target.Close()
		return
	}

	start := time.Now()
	sent, recv := relay(conn, br, target)
	if !s.cfg.Quiet {
		log.Printf("SOCKS5 隧道关闭 %s -> %s 上行 %d B 下行 %d B 耗时 %s",
			conn.RemoteAddr(), dst, sent, recv, time.Since(start).Round(time.Millisecond))
	}
}

// socks5Reply 向客户端写 SOCKS5 应答。
func (s *Server) socks5Reply(conn net.Conn, rep byte, ip net.IP, port uint16) error {
	reply := []byte{socks5Version, rep, 0x00}
	if ip == nil {
		ip = net.IPv4zero
	}
	if ip4 := ip.To4(); ip4 != nil {
		reply = append(reply, socks5AtypIPv4)
		reply = append(reply, ip4...)
	} else {
		reply = append(reply, socks5AtypIPv6)
		reply = append(reply, ip.To16()...)
	}
	reply = append(reply, byte(port>>8), byte(port&0xFF))
	_, err := conn.Write(reply)
	return err
}

// readSOCKS5Addr 根据地址类型读取目标地址，返回主机名或 IP 字符串。
func readSOCKS5Addr(br *bufio.Reader, atyp byte) (string, error) {
	switch atyp {
	case socks5AtypIPv4:
		ip := make([]byte, 4)
		if _, err := io.ReadFull(br, ip); err != nil {
			return "", err
		}
		return net.IP(ip).String(), nil
	case socks5AtypDomain:
		name, err := readLengthPrefixed(br)
		if err != nil {
			return "", err
		}
		return string(name), nil
	case socks5AtypIPv6:
		ip := make([]byte, 16)
		if _, err := io.ReadFull(br, ip); err != nil {
			return "", err
		}
		return net.IP(ip).String(), nil
	default:
		return "", fmt.Errorf("不支持的地址类型: %d", atyp)
	}
}

// readLengthPrefixed 读取一个长度前缀 + 内容的字节串。
func readLengthPrefixed(br *bufio.Reader) ([]byte, error) {
	n, err := br.ReadByte()
	if err != nil {
		return nil, err
	}
	buf := make([]byte, int(n))
	if _, err := io.ReadFull(br, buf); err != nil {
		return nil, err
	}
	return buf, nil
}
