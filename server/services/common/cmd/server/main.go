// Command server 提供跨产品公共支付页与第三方 Webhook 网关服务的启动与优雅停机入口。
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
)

// main 装配公共网关 HTTP 应用并监听系统信号实现优雅退出。
func main() {
	application, cleanup, err := wireApp()
	if err != nil {
		log.Fatalf("build common application: %v", err)
	}
	defer cleanup()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := application.Run(ctx); err != nil {
		log.Printf("common server stopped: %v", err)
	}
}
