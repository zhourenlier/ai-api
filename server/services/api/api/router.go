// Package api 负责按 OpenAPI 契约组织用户端路由分组与中间件挂载顺序。
package api

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	v1 "project.com/services/api/api/v1"
	"project.com/services/common"
)

// RouteMiddlewares 聚合用户端业务路由所需的保护中间件链（产品解析、维护拦截、可选用户鉴权、设备解析、强制鉴权）。
type RouteMiddlewares struct {
	ResolveProduct   gin.HandlerFunc
	CheckMaintenance gin.HandlerFunc
	OptionalUserAuth gin.HandlerFunc
	ResolveDevice    gin.HandlerFunc
	RequireUserAuth  gin.HandlerFunc
}

// RegisterRoutes 注册用户端健康检查及受 ResolveProduct -> CheckProductMaintenance -> OptionalUserAuth -> ResolveDevice 保护的业务路由。
func RegisterRoutes(
	router *gin.Engine,
	health *common.Health,
	servers *v1.Servers,
	middlewares RouteMiddlewares,
) {
	healthHandler := func(ctx *gin.Context) {
		httpx.Success(ctx, struct {
			Service string `json:"service"`
		}{Service: health.Service()}, "service is healthy")
	}
	router.GET("/health", healthHandler)
	router.GET("/api/v1/health", healthHandler)

	if servers == nil {
		return
	}
	apiV1 := router.Group("/api/v1")
	if middlewares.ResolveProduct != nil {
		apiV1.Use(middlewares.ResolveProduct)
	}
	if middlewares.CheckMaintenance != nil {
		apiV1.Use(middlewares.CheckMaintenance)
	}
	if middlewares.OptionalUserAuth != nil {
		apiV1.Use(middlewares.OptionalUserAuth)
	}
	if middlewares.ResolveDevice != nil {
		apiV1.Use(middlewares.ResolveDevice)
	}
	requireAuth := middlewares.RequireUserAuth
	if requireAuth == nil {
		requireAuth = common.RequireUserAuth()
	}
	if servers.User != nil {
		apiV1.POST("/users", servers.User.Register)
		apiV1.POST("/users/login", servers.User.Login)
		apiV1.GET("/users/me", requireAuth, servers.User.Me)
		apiV1.GET("/users/:id", requireAuth, servers.User.Get)
	}
	if servers.Event != nil {
		apiV1.POST("/events/report", servers.Event.Report)
	}
	apiV1.POST("/batch/query", v1.NewBatchQueryHandler(router))
}
