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
	srv := proxy.NewServer(cfg)

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Fatalf("服务退出: %v", err)
	case <-sig:
		log.Println("收到退出信号，正在关闭...")
	}

	if err := srv.Shutdown(); err != nil {
		log.Printf("关闭失败: %v", err)
	}
	log.Println("已退出")
}
