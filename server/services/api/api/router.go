package api

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/common"
)

// RegisterRoutes keeps the public API route contract in one transport-only location.
// RegisterRoutes 注册用户端现有健康检查路由。
func RegisterRoutes(router *gin.Engine, health *common.Health) {
	healthHandler := func(ctx *gin.Context) {
		httpx.Success(ctx, struct {
			Service string `json:"service"`
		}{Service: health.Service()}, "service is healthy")
	}
	router.GET("/health", healthHandler)
	router.GET("/api/v1/health", healthHandler)
}
