// Package httpmw 承载跨 HTTP 服务复用的追踪、访问日志、CORS、产品解析与单产品维护拦截中间件。
package httpmw

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/httpx"
	"project.com/pkg/observability"
)

// Middleware 封装跨 HTTP 进程共享的无业务语义基础中间件。
type Middleware struct {
	allowedOrigins map[string]struct{}
	logger         *slog.Logger
	service        string
	metrics        *observability.Metrics
	tracingEnabled bool
}

// NewMiddleware 按配置跨域白名单与日志器创建公共 HTTP 中间件集合（保持向后兼容）。
func NewMiddleware(config *conf.Configs, logger *slog.Logger) *Middleware {
	return NewMiddlewareWithMetrics(config, logger, nil)
}

// NewMiddlewareWithMetrics 创建带 Prometheus HTTP 黄金指标与 W3C traceparent 透传能力的公共 HTTP 中间件集合。
func NewMiddlewareWithMetrics(config *conf.Configs, logger *slog.Logger, metrics *observability.Metrics) *Middleware {
	if logger == nil {
		logger = slog.Default()
	}
	allowedOrigins := make(map[string]struct{}, len(config.Other.AllowOrigins)+2)
	for _, origin := range config.Other.AllowOrigins {
		if trimmed := strings.TrimSpace(origin); trimmed != "" {
			allowedOrigins[trimmed] = struct{}{}
		}
	}
	for _, key := range []string{"common_url", "web_url"} {
		if raw := strings.TrimSpace(config.URLVars[key]); raw != "" {
			if parsed, err := url.Parse(raw); err == nil && parsed.Scheme != "" && parsed.Host != "" {
				allowedOrigins[parsed.Scheme+"://"+parsed.Host] = struct{}{}
			}
		}
	}
	return &Middleware{
		allowedOrigins: allowedOrigins,
		logger:         logger,
		service:        config.Server.Service,
		metrics:        metrics,
		tracingEnabled: config.Observability.Tracing.IsEnabled(),
	}
}

// Common 返回所有 HTTP 服务默认挂载的请求追踪日志、统一信封 Panic 恢复与跨域中间件链。
func (m *Middleware) Common() []gin.HandlerFunc {
	return []gin.HandlerFunc{m.requestLogger(), m.recovery(), m.cors()}
}

// recovery 捕获未处理 Panic，输出结构化错误日志并返回标准 500 JSON 信封。
func (m *Middleware) recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(ctx *gin.Context, recovered any) {
		requestID, _ := ctx.Get(httpx.RequestIDKey)
		if m.logger != nil {
			m.logger.Error("http panic recovered",
				"request_id", requestID,
				"action", ctx.FullPath(),
				"method", ctx.Request.Method,
				"panic", recovered,
			)
		}
		httpx.Failure(ctx, http.StatusInternalServerError, "INTERNAL_ERROR", "服务暂时不可用")
		ctx.Abort()
	})
}

// cors 按配置白名单设置跨域响应头（含加密传输头 X-Encrypt / X-Encrypt-Key 与响应暴露头 X-Encrypted）并处理预检请求。
func (m *Middleware) cors() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		origin := ctx.GetHeader("Origin")
		if _, ok := m.allowedOrigins[origin]; ok {
			ctx.Header("Access-Control-Allow-Origin", origin)
			ctx.Header("Vary", "Origin")
			ctx.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID, X-Product-Key, X-Device-Code, X-Device-Os, X-Encrypt, X-Encrypt-Key, traceparent")
			ctx.Header("Access-Control-Expose-Headers", "X-Request-ID, X-Encrypted, Retry-After, traceparent")
			ctx.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if ctx.Request.Method == http.MethodOptions {
			ctx.Status(http.StatusNoContent)
			ctx.Abort()
			return
		}
		ctx.Next()
	}
}

// requestLogger 为每次请求注入 X-Request-ID 与 W3C traceparent，并在结束后记录 Prometheus 指标与结构化 JSON 日志。
func (m *Middleware) requestLogger() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		requestID := ctx.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = newRequestID()
		}
		ctx.Set(httpx.RequestIDKey, requestID)
		ctx.Header("X-Request-ID", requestID)

		traceID := ""
		if m.tracingEnabled {
			tc := observability.ParseOrGenerateTraceparent(ctx.GetHeader(observability.TraceparentHeader))
			traceID = tc.TraceID
			ctx.Request = ctx.Request.WithContext(observability.WithTraceContext(ctx.Request.Context(), tc))
			ctx.Header(observability.TraceparentHeader, tc.Format())
		}

		m.metrics.IncHTTPInFlight(m.service)
		defer m.metrics.DecHTTPInFlight(m.service)

		started := time.Now()
		ctx.Next()
		elapsed := time.Since(started)

		m.metrics.ObserveHTTPRequest(m.service, ctx.Request.Method, ctx.FullPath(), ctx.Writer.Status(), elapsed)

		code, _ := ctx.Get(httpx.ResponseCodeKey)
		productID, _ := ctx.Get(httpx.ProductIDKey)
		result := "success"
		if ctx.Writer.Status() >= http.StatusBadRequest {
			result = "failure"
		}
		m.logger.Info("request completed",
			"request_id", requestID,
			"trace_id", traceID,
			"product_id", productID,
			"action", ctx.FullPath(),
			"batch_sub", httpx.IsBatchSubRequest(ctx.Request.Context()),
			"result", result,
			"code", code,
			"duration_ms", elapsed.Milliseconds(),
		)
	}
}

// newRequestID 生成 24 位随机十六进制请求追踪 ID。
func newRequestID() string {
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err != nil {
		return "request-id-unavailable"
	}
	return hex.EncodeToString(bytes)
}
