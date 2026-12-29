package proxy

import (
	"bufio"
	"errors"
	"io"
	"log"
	"net"
	"sync"
)

// Server 是混合代理服务器：同一端口同时支持 HTTP CONNECT 与 SOCKS5。
type Server struct {
	cfg      *Config
	listener net.Listener
	sem      chan struct{} // 并发连接数信号量，nil 表示不限制
}

// NewServer 根据配置创建代理服务器，并立即建立监听。
func NewServer(cfg *Config) (*Server, error) {
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, listener: ln}
	if cfg.MaxConns > 0 {
		s.sem = make(chan struct{}, cfg.MaxConns)
	}
	return s, nil
}

// Addr 返回监听地址。
func (s *Server) Addr() net.Addr {
	return s.listener.Addr()
}

// Serve 启动 accept 循环，阻塞直到服务关闭。
func (s *Server) Serve() error {
	log.Printf("混合代理启动，监听 %s（HTTP CONNECT + SOCKS5，认证：%v）",
		s.cfg.Listen, s.cfg.AuthEnabled())

	for {
		conn, err := s.listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			log.Printf("接受连接失败: %v", err)
			continue
		}
		if !s.acquire() {
			conn.Close()
			continue
		}
		go func() {
			defer s.release()
			s.handleConn(conn)
		}()
	}
}

// acquire 尝试占用一个并发连接名额，满则返回 false。
func (s *Server) acquire() bool {
	if s.sem == nil {
		return true
	}
	select {
	case s.sem <- struct{}{}:
		return true
	default:
		return false
	}
}

// release 释放一个并发连接名额。
func (s *Server) release() {
	if s.sem != nil {
		<-s.sem
	}
}

// Shutdown 关闭监听。
func (s *Server) Shutdown() error {
	if s.listener != nil {
		return s.listener.Close()
	}
	return nil
}

// handleConn 检测首字节，分发到 HTTP 或 SOCKS5 处理。
func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	br := bufio.NewReader(conn)
	first, err := br.Peek(1)
	if err != nil {
		return
	}
	switch first[0] {
	case 0x05: // SOCKS5 版本号
		s.handleSOCKS5(conn, br)
	default: // HTTP 请求（CONNECT ...）
		s.handleHTTP(conn, br)
	}
}

// relay 双向桥接客户端连接与目标连接，返回上下行字节数。
// br 可能已缓冲部分数据，先转发缓冲内容再转发原始连接。
func relay(conn net.Conn, br *bufio.Reader, target net.Conn) (sent, recv int64) {
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		if br != nil && br.Buffered() > 0 {
			n, _ := io.CopyN(target, br, int64(br.Buffered()))
			sent += n
		}
		n, _ := io.Copy(target, conn)
		sent += n
		target.Close()
	}()

	go func() {
		defer wg.Done()
		n, _ := io.Copy(conn, target)
		recv = n
		conn.Close()
	}()

	wg.Wait()
	return sent, recv
}
