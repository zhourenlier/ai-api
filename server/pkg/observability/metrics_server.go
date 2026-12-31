package observability

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"project.com/conf"
)

const metricsShutdownTimeout = 5 * time.Second

// MetricsServer 承载与公网业务端口物理隔离的独立内网 /metrics HTTP 服务，并强制校验 IP/CIDR 白名单。
type MetricsServer struct {
	server  *http.Server
	logger  *slog.Logger
	service string
}

// NewMetricsServer 按配置构建独立内网指标服务器；未开启或未配置地址时返回 nil。
func NewMetricsServer(cfg conf.MetricsConfig, service string, metrics *Metrics, logger *slog.Logger) *MetricsServer {
	if !cfg.IsEnabled() || metrics == nil {
		return nil
	}
	addr := cfg.AddrForService(service)
	if addr == "" {
		return nil
	}
	if logger == nil {
		logger = slog.Default()
	}
	mux := http.NewServeMux()
	mux.Handle("/metrics", ipWhitelistMiddleware(cfg, metrics.Handler()))
	return &MetricsServer{
		server: &http.Server{
			Addr:              addr,
			Handler:           mux,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      15 * time.Second,
			IdleTimeout:       30 * time.Second,
		},
		logger:  logger,
		service: service,
	}
}

// Start 在后台协程启动内网 /metrics 监听并在 ctx 取消时自动优雅关闭（绑定失败仅记告警日志，不阻断主业务服务）。
func (s *MetricsServer) Start(ctx context.Context) {
	if s == nil || s.server == nil {
		return
	}
	go func() {
		s.logger.Info("metrics server starting", "address", s.server.Addr)
		if err := s.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.logger.Warn("metrics server stopped with error", "address", s.server.Addr, "error", err)
		}
	}()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), metricsShutdownTimeout)
		defer cancel()
		_ = s.server.Shutdown(shutdownCtx)
	}()
}

// Handler 返回带 IP 白名单保护的底层 HTTP Handler，便于单元测试直接经 httptest 验证拦截行为。
func (s *MetricsServer) Handler() http.Handler {
	if s == nil || s.server == nil {
		return http.NotFoundHandler()
	}
	return s.server.Handler
}

// ipWhitelistMiddleware 校验抓取 /metrics 的客户端远程 IP 是否命中白名单，未命中返回 403 Forbidden。
func ipWhitelistMiddleware(cfg conf.MetricsConfig, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawIP := extractRemoteIP(r.RemoteAddr)
		if !cfg.IsIPAllowed(rawIP) {
			http.Error(w, "metrics access forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// extractRemoteIP 从 RemoteAddr（ip:port 或纯 IP）中剥离端口返回纯 IP 字符串。
func extractRemoteIP(remoteAddr string) string {
	trimmed := strings.TrimSpace(remoteAddr)
	if trimmed == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		return host
	}
	return strings.Trim(trimmed, "[]")
}
