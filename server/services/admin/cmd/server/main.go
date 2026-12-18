// Command server 提供管理端 HTTP 服务的启动与优雅停机入口。
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
)

// main 装配管理端 HTTP 应用并监听系统信号实现优雅退出。
func main() {
	application, cleanup, err := wireApp()
	if err != nil {
		log.Fatalf("build admin application: %v", err)
	}
	defer cleanup()
	context, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := application.Run(context); err != nil {
		log.Printf("admin server stopped: %v", err)
	}
}
