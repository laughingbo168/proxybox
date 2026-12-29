package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"proxybox/internal/proxy"
)

func main() {
	cfg := proxy.LoadConfig()

	srv, err := proxy.NewServer(cfg)
	if err != nil {
		log.Fatalf("监听失败: %v", err)
	}

	errCh := make(chan error, 2)
	go func() { errCh <- srv.Serve() }()

	var ssSrv *proxy.SSServer
	if cfg.SSListen != "" {
		ssSrv, err = proxy.NewSSServer(cfg)
		if err != nil {
			log.Fatalf("Shadowsocks 监听失败: %v", err)
		}
		go func() { errCh <- ssSrv.Serve() }()
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Fatalf("服务退出: %v", err)
	case <-sig:
		log.Println("收到退出信号，正在关闭...")
	}

	if ssSrv != nil {
		_ = ssSrv.Shutdown()
	}
	if err := srv.Shutdown(); err != nil {
		log.Printf("关闭失败: %v", err)
	}
	log.Println("已退出")
}
