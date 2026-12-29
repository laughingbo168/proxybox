package proxy

import (
	"bufio"
	"log"
	"net"
	"strings"
	"time"
)

// maxHeaderBytes 是 HTTP 请求头（含请求行）的最大字节数。
const maxHeaderBytes = 64 * 1024

// handleHTTP 处理 HTTP CONNECT 请求（手动解析，无需 net/http）。
func (s *Server) handleHTTP(conn net.Conn, br *bufio.Reader) {
	// 读请求行，如 "CONNECT example.com:443 HTTP/1.1"
	reqLine, err := br.ReadString('\n')
	if err != nil {
		return
	}
	fields := strings.Fields(reqLine)
	if len(fields) != 3 || !strings.EqualFold(fields[0], "CONNECT") {
		conn.Write([]byte("HTTP/1.1 405 Method Not Allowed\r\nContent-Length: 0\r\n\r\n"))
		return
	}
	dst := fields[1]

	// 读头部，提取 Proxy-Authorization
	proxyAuth := ""
	total := len(reqLine)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return
		}
		total += len(line)
		if total > maxHeaderBytes {
			conn.Write([]byte("HTTP/1.1 431 Request Header Fields Too Large\r\nContent-Length: 0\r\n\r\n"))
			return
		}
		if line == "\r\n" || line == "\n" {
			break
		}
		if k, v, ok := strings.Cut(line, ":"); ok {
			if strings.EqualFold(strings.TrimSpace(k), "Proxy-Authorization") {
				proxyAuth = strings.TrimSpace(v)
			}
		}
	}

	// 认证
	if !s.cfg.authorizeBasic(proxyAuth) {
		time.Sleep(authFailDelay)
		conn.Write([]byte("HTTP/1.1 407 Proxy Authentication Required\r\nProxy-Authenticate: Basic realm=\"proxy\"\r\nContent-Length: 0\r\n\r\n"))
		return
	}

	// 连接目标
	target, err := net.DialTimeout("tcp", dst, s.cfg.DialTimeout)
	if err != nil {
		if !s.cfg.Quiet {
			log.Printf("连接目标失败 %s <- %s: %v", dst, conn.RemoteAddr(), err)
		}
		conn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n"))
		return
	}

	// 回 200 建立隧道
	if _, err := conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		target.Close()
		return
	}

	start := time.Now()
	sent, recv := relay(conn, br, target)
	if !s.cfg.Quiet {
		log.Printf("HTTP 隧道关闭 %s -> %s 上行 %d B 下行 %d B 耗时 %s",
			conn.RemoteAddr(), dst, sent, recv, time.Since(start).Round(time.Millisecond))
	}
}
