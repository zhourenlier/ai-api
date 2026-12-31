// Package app 负责封装 HTTP 服务进程的监听启动与优雅关闭生命周期。
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/observability"
)

const shutdownTimeout = 10 * time.Second

// HTTPApplication 包装标准 http.Server、日志器及可选的独立内网 /metrics 服务器，统一控制服务启停。
type HTTPApplication struct {
	server        *http.Server
	metricsServer *observability.MetricsServer
	logger        *slog.Logger
}

// NewHTTPApplication 校验监听端口并构建带读头超时保护与独立内网 /metrics 服务的 HTTP 应用实例。
func NewHTTPApplication(config *conf.Configs, engine *gin.Engine, logger *slog.Logger, metrics *observability.Metrics) (*HTTPApplication, func(), error) {
	if config.Server.Http.Port == 0 {
		return nil, nil, fmt.Errorf("http server port must be positive")
	}
	application := &HTTPApplication{
		server: &http.Server{
			Addr:              config.Server.Address(),
			Handler:           engine,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       60 * time.Second,
		},
		metricsServer: observability.NewMetricsServer(config.Observability.Metrics, config.Server.Service, metrics, logger),
		logger:        logger,
	}
	return application, func() {}, nil
}

// Run 启动 HTTP 与独立内网 /metrics 监听，并在上下文取消时执行带超时上限的优雅关闭。
func (application *HTTPApplication) Run(ctx context.Context) error {
	application.metricsServer.Start(ctx)
	errorsChannel := make(chan error, 1)
	go func() {
		application.logger.Info("http server starting", "address", application.server.Addr)
		if err := application.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errorsChannel <- err
		}
		close(errorsChannel)
	}()

	select {
	case err := <-errorsChannel:
		return err
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		application.logger.Info("http server stopping")
		return application.server.Shutdown(shutdownContext)
	}
}

// RunWithSignal 统一执行 HTTP 应用装配、SIGINT/SIGTERM 信号监听与优雅关闭，退出前始终执行 cleanup 释放连接池资源。
func RunWithSignal(serviceName string, build func() (*HTTPApplication, func(), error)) {
	application, cleanup, err := build()
	if err != nil {
		log.Fatalf("build %s application: %v", serviceName, err)
	}
	defer cleanup()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := application.Run(ctx); err != nil {
		log.Printf("%s server stopped: %v", serviceName, err)
	}
}
