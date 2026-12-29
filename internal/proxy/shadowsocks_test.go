package proxy

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"testing"
	"time"
)

// startTCPEcho 启动本地 TCP echo 服务器，返回其地址与关闭函数。
func startTCPEcho(t *testing.T) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("启动 echo 失败: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				io.Copy(c, c)
			}()
		}
	}()
	return ln.Addr().String(), func() { ln.Close(); <-done }
}

// startSSServer 启动 Shadowsocks 服务器，返回其地址与关闭函数。
func startSSServer(t *testing.T, password string) (string, func()) {
	t.Helper()
	srv, err := NewSSServer(&Config{SSListen: "127.0.0.1:0", SSPassword: password, DialTimeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("启动 ss 服务器失败: %v", err)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve() }()
	return srv.Addr().String(), func() {
		srv.Shutdown()
		select {
		case <-errCh:
		case <-time.After(time.Second):
		}
	}
}

// ssDial 以 Shadowsocks 客户端身份连接服务器，返回连接与加解密流。
func ssDial(t *testing.T, serverAddr, password string) (net.Conn, *ssWriter, *ssReader) {
	t.Helper()
	conn, err := net.Dial("tcp", serverAddr)
	if err != nil {
		t.Fatalf("连接 ss 服务器失败: %v", err)
	}
	master := evpBytesToKey(password, ssKeySize)
	salt := make([]byte, ssSaltSize) // 测试用固定零盐，客户端与服务端派生一致即可
	subkey := hkdfSHA1(master, salt, []byte("ss-subkey"), ssKeySize)
	block, err := aes.NewCipher(subkey)
	if err != nil {
		t.Fatalf("aes: %v", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatalf("gcm: %v", err)
	}
	if _, err := conn.Write(salt); err != nil {
		t.Fatalf("写 salt 失败: %v", err)
	}
	return conn, newSSWriter(conn, aead), newSSReader(conn, aead)
}

func TestShadowsocksTunnel(t *testing.T) {
	echoAddr, stopEcho := startTCPEcho(t)
	defer stopEcho()
	ssAddr, stopSS := startSSServer(t, "test123")
	defer stopSS()

	conn, w, r := ssDial(t, ssAddr, "test123")
	defer conn.Close()

	host, portStr, err := net.SplitHostPort(echoAddr)
	if err != nil {
		t.Fatalf("解析 echo 地址失败: %v", err)
	}
	port, _ := strconv.Atoi(portStr)

	// 写地址块：ATYP=0x01(IPv4) + 4 字节 IP + 2 字节端口
	addr := append([]byte{0x01}, net.ParseIP(host).To4()...)
	addr = binary.BigEndian.AppendUint16(addr, uint16(port))
	if _, err := w.Write(addr); err != nil {
		t.Fatalf("写地址失败: %v", err)
	}

	// 40KB 数据，跨多个 ss 块（0x3FFF = 16383），验证分块加解密
	payload := make([]byte, 40*1024)
	for i := range payload {
		payload[i] = byte(i)
	}
	if _, err := w.Write(payload); err != nil {
		t.Fatalf("写数据失败: %v", err)
	}

	buf := make([]byte, len(payload))
	if _, err := io.ReadFull(r, buf); err != nil {
		t.Fatalf("读回显失败: %v", err)
	}
	if !bytes.Equal(buf, payload) {
		t.Fatalf("回显不匹配，长度 %d", len(buf))
	}
}
