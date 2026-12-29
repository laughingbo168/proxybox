package proxy

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"sync"
	"time"
)

// Shadowsocks（SIP004 AEAD）相关常量。
const (
	ssKeySize      = 32    // aes-256 密钥长度
	ssSaltSize     = 32    // 连接首包盐长度
	ssNonceSize    = 12    // AEAD nonce 长度
	ssTagSize      = 16    // AEAD tag 长度
	ssMaxChunkSize = 0x3FFF // 单块明文上限（16383 字节）
)

// evpBytesToKey 用 MD5 从密码派生 master key（与 go-shadowsocks2 / shadowsocks-libev 一致）。
func evpBytesToKey(password string, keyLen int) []byte {
	var b, prev []byte
	h := md5.New()
	for len(b) < keyLen {
		h.Reset()
		h.Write(prev)
		h.Write([]byte(password))
		b = h.Sum(b)
		prev = b[len(b)-h.Size():]
	}
	return b[:keyLen]
}

// hkdfSHA1 实现 HKDF-SHA1（RFC 5869），用于派生 subkey。
func hkdfSHA1(secret, salt, info []byte, keyLen int) []byte {
	mac := hmac.New(sha1.New, salt)
	mac.Write(secret)
	prk := mac.Sum(nil)

	var out, prev []byte
	for i := byte(1); len(out) < keyLen; i++ {
		mac := hmac.New(sha1.New, prk)
		mac.Write(prev)
		mac.Write(info)
		mac.Write([]byte{i})
		prev = mac.Sum(nil)
		out = append(out, prev...)
	}
	return out[:keyLen]
}

// incrementNonce 小端递增 nonce 计数器。
func incrementNonce(nonce []byte) {
	for i := range nonce {
		nonce[i]++
		if nonce[i] != 0 {
			return
		}
	}
}

// ssReader 从连接读取并解密 Shadowsocks 分块流。
type ssReader struct {
	conn  net.Conn
	aead  cipher.AEAD
	nonce []byte
	buf   []byte
}

func newSSReader(conn net.Conn, aead cipher.AEAD) *ssReader {
	return &ssReader{conn: conn, aead: aead, nonce: make([]byte, ssNonceSize)}
}

func (r *ssReader) Read(p []byte) (int, error) {
	if len(r.buf) > 0 {
		n := copy(p, r.buf)
		r.buf = r.buf[n:]
		return n, nil
	}

	// 解密长度字段（2 字节明文 → 2+tag 字节密文）
	lenCipher := make([]byte, 2+ssTagSize)
	if _, err := io.ReadFull(r.conn, lenCipher); err != nil {
		return 0, err
	}
	lenPlain, err := r.aead.Open(nil, r.nonce, lenCipher, nil)
	if err != nil {
		return 0, err
	}
	incrementNonce(r.nonce)
	chunkLen := int(binary.BigEndian.Uint16(lenPlain))
	if chunkLen > ssMaxChunkSize {
		return 0, fmt.Errorf("ss 块长度异常: %d", chunkLen)
	}

	// 解密 payload（chunkLen 字节明文 → chunkLen+tag 字节密文）
	payloadCipher := make([]byte, chunkLen+ssTagSize)
	if _, err := io.ReadFull(r.conn, payloadCipher); err != nil {
		return 0, err
	}
	plaintext, err := r.aead.Open(nil, r.nonce, payloadCipher, nil)
	if err != nil {
		return 0, err
	}
	incrementNonce(r.nonce)
	r.buf = plaintext

	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}

// ssWriter 加密并写入 Shadowsocks 分块流到连接。
type ssWriter struct {
	conn  net.Conn
	aead  cipher.AEAD
	nonce []byte
}

func newSSWriter(conn net.Conn, aead cipher.AEAD) *ssWriter {
	return &ssWriter{conn: conn, aead: aead, nonce: make([]byte, ssNonceSize)}
}

func (w *ssWriter) Write(p []byte) (int, error) {
	total := 0
	for len(p) > 0 {
		chunk := p
		if len(chunk) > ssMaxChunkSize {
			chunk = chunk[:ssMaxChunkSize]
		}

		// 加密长度字段
		var lenBuf [2]byte
		binary.BigEndian.PutUint16(lenBuf[:], uint16(len(chunk)))
		lenCipher := w.aead.Seal(nil, w.nonce, lenBuf[:], nil)
		incrementNonce(w.nonce)

		// 加密 payload
		payloadCipher := w.aead.Seal(nil, w.nonce, chunk, nil)
		incrementNonce(w.nonce)

		buf := make([]byte, 0, len(lenCipher)+len(payloadCipher))
		buf = append(buf, lenCipher...)
		buf = append(buf, payloadCipher...)
		if _, err := w.conn.Write(buf); err != nil {
			return total, err
		}
		total += len(chunk)
		p = p[len(chunk):]
	}
	return total, nil
}

// SSServer 是 Shadowsocks 服务器（aes-256-gcm）。
type SSServer struct {
	cfg      *Config
	listener net.Listener
	key      []byte // 派生的 master key
}

// NewSSServer 创建 Shadowsocks 服务器并建立监听。
func NewSSServer(cfg *Config) (*SSServer, error) {
	if cfg.SSPassword == "" {
		return nil, fmt.Errorf("Shadowsocks 密码为空")
	}
	ln, err := net.Listen("tcp", cfg.SSListen)
	if err != nil {
		return nil, err
	}
	return &SSServer{
		cfg:      cfg,
		listener: ln,
		key:      evpBytesToKey(cfg.SSPassword, ssKeySize),
	}, nil
}

// Addr 返回监听地址。
func (s *SSServer) Addr() net.Addr {
	return s.listener.Addr()
}

// Serve 启动 accept 循环，阻塞直到服务关闭。
func (s *SSServer) Serve() error {
	log.Printf("Shadowsocks 启动，监听 %s（aes-256-gcm）", s.cfg.SSListen)
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			log.Printf("Shadowsocks 接受连接失败: %v", err)
			continue
		}
		go s.handleConn(conn)
	}
}

// Shutdown 关闭监听。
func (s *SSServer) Shutdown() error {
	return s.listener.Close()
}

// handleConn 处理一个 Shadowsocks 连接。
func (s *SSServer) handleConn(conn net.Conn) {
	defer conn.Close()

	salt := make([]byte, ssSaltSize)
	if _, err := io.ReadFull(conn, salt); err != nil {
		return
	}

	subkey := hkdfSHA1(s.key, salt, []byte("ss-subkey"), ssKeySize)
	block, err := aes.NewCipher(subkey)
	if err != nil {
		return
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return
	}

	reader := newSSReader(conn, aead)
	writer := newSSWriter(conn, aead)

	dst, err := readSSAddr(reader)
	if err != nil {
		return
	}

	target, err := net.DialTimeout("tcp", dst, s.cfg.DialTimeout)
	if err != nil {
		if !s.cfg.Quiet {
			log.Printf("Shadowsocks 连接目标失败 %s <- %s: %v", dst, conn.RemoteAddr(), err)
		}
		return
	}

	start := time.Now()
	sent, recv := relaySS(conn, reader, writer, target)
	if !s.cfg.Quiet {
		log.Printf("Shadowsocks 隧道关闭 %s -> %s 上行 %d B 下行 %d B 耗时 %s",
			conn.RemoteAddr(), dst, sent, recv, time.Since(start).Round(time.Millisecond))
	}
}

// readSSAddr 从已解密的流精确读取目标地址（不预读，剩余数据留在流中）。
func readSSAddr(r io.Reader) (string, error) {
	var atyp [1]byte
	if _, err := io.ReadFull(r, atyp[:]); err != nil {
		return "", err
	}
	var host string
	switch atyp[0] {
	case socks5AtypIPv4:
		b := make([]byte, 4)
		if _, err := io.ReadFull(r, b); err != nil {
			return "", err
		}
		host = net.IP(b).String()
	case socks5AtypIPv6:
		b := make([]byte, 16)
		if _, err := io.ReadFull(r, b); err != nil {
			return "", err
		}
		host = net.IP(b).String()
	case socks5AtypDomain:
		var l [1]byte
		if _, err := io.ReadFull(r, l[:]); err != nil {
			return "", err
		}
		b := make([]byte, int(l[0]))
		if _, err := io.ReadFull(r, b); err != nil {
			return "", err
		}
		host = string(b)
	default:
		return "", fmt.Errorf("不支持的地址类型: %d", atyp[0])
	}
	var portBytes [2]byte
	if _, err := io.ReadFull(r, portBytes[:]); err != nil {
		return "", err
	}
	port := binary.BigEndian.Uint16(portBytes[:])
	return net.JoinHostPort(host, strconv.Itoa(int(port))), nil
}

// relaySS 双向桥接 Shadowsocks 连接与目标连接。
// 上行：从 reader（已解密）读明文写 target；下行：从 target 读明文加密后写 conn。
func relaySS(conn net.Conn, reader *ssReader, writer *ssWriter, target net.Conn) (sent, recv int64) {
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		n, _ := io.Copy(target, reader)
		sent = n
		target.Close()
	}()

	go func() {
		defer wg.Done()
		n, _ := io.Copy(writer, target)
		recv = n
		conn.Close()
	}()

	wg.Wait()
	return sent, recv
}
