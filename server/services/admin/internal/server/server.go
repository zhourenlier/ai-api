// Package server 负责创建管理端 Gin 引擎、装配服务级中间件并注册路由。
package server

import (
	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/httpmw"
	adminapi "project.com/services/admin/api"
	v1 "project.com/services/admin/api/v1"
)

// New 创建管理端 Gin engine，并按顺序挂载公共、审计、认证、产品上下文解析与路由能力。
func New(
	config *conf.Configs,
	health *httpmw.Health,
	middleware *httpmw.Middleware,
	servers *v1.Servers,
	auth *AuthMiddleware,
	productResolver *httpmw.ProductResolverMiddleware,
) *gin.Engine {
	engine := gin.New()
	engine.Use(middleware.Common()...)
	engine.Use(auth.WriteTelemetry())
	var resolveHandler gin.HandlerFunc
	if productResolver != nil {
		resolveHandler = productResolver.Handler()
	}
	adminapi.RegisterRoutes(engine, health, servers, adminapi.RouteMiddlewares{
		Authenticate:   auth.Authenticate(),
		Authorize:      auth.Authorize,
		Audit:          auth.Audit,
		ResolveProduct: resolveHandler,
	})
	return engine
}
