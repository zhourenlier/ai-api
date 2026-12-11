package unit

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/httpx"
	"project.com/services/common"
)

func TestCommonMiddlewarePropagatesRequestIDAndCORS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	config := &conf.Configs{Server: conf.Server{Service: "test"}, Other: conf.Other{AllowOrigins: []string{"https://example.test"}}}
	engine := gin.New()
	engine.Use(common.NewMiddleware(config, slog.New(slog.NewTextHandler(io.Discard, nil))).Common()...)
	engine.GET("/health", func(ctx *gin.Context) { httpx.Success(ctx, gin.H{"ok": true}, "ok") })

	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	request.Header.Set("Origin", "https://example.test")
	request.Header.Set("X-Request-ID", "trace-123")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("X-Request-ID"); got != "trace-123" {
		t.Fatalf("request id = %q", got)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "https://example.test" {
		t.Fatalf("cors origin = %q", got)
	}
}
