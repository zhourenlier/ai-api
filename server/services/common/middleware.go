package common

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/httpx"
)

// Middleware owns HTTP capabilities shared by API processes, not business rules.
type Middleware struct {
	allowedOrigins map[string]struct{}
	logger         *slog.Logger
	service        string
}

func NewMiddleware(config *conf.Configs, logger *slog.Logger) *Middleware {
	allowedOrigins := make(map[string]struct{}, len(config.Other.AllowOrigins))
	for _, origin := range config.Other.AllowOrigins {
		allowedOrigins[origin] = struct{}{}
	}
	return &Middleware{allowedOrigins: allowedOrigins, logger: logger, service: config.Server.Service}
}

func (m *Middleware) Common() []gin.HandlerFunc {
	return []gin.HandlerFunc{gin.Recovery(), m.requestLogger(), m.cors()}
}

// Audit is transport-only audit telemetry. Business audit records remain in admin Usecases.
func (m *Middleware) Audit() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Next()
		if ctx.Request.Method == http.MethodGet || ctx.Request.Method == http.MethodHead || ctx.Request.Method == http.MethodOptions {
			return
		}
		requestID, _ := ctx.Get(httpx.RequestIDKey)
		m.logger.Info("admin audit event", "request_id", requestID, "action", ctx.FullPath(), "status", ctx.Writer.Status())
	}
}

func (m *Middleware) cors() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		origin := ctx.GetHeader("Origin")
		if _, ok := m.allowedOrigins[origin]; ok {
			ctx.Header("Access-Control-Allow-Origin", origin)
			ctx.Header("Vary", "Origin")
			ctx.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID")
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

func (m *Middleware) requestLogger() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		requestID := ctx.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = newRequestID()
		}
		ctx.Set(httpx.RequestIDKey, requestID)
		ctx.Header("X-Request-ID", requestID)
		started := time.Now()
		ctx.Next()
		code, _ := ctx.Get(httpx.ResponseCodeKey)
		result := "success"
		if ctx.Writer.Status() >= http.StatusBadRequest {
			result = "failure"
		}
		m.logger.Info("request completed", "request_id", requestID, "service", m.service, "action", ctx.FullPath(), "result", result, "code", code, "duration_ms", time.Since(started).Milliseconds())
	}
}

func newRequestID() string {
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err != nil {
		return "request-id-unavailable"
	}
	return hex.EncodeToString(bytes)
}
