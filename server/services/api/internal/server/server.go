// Package server 负责创建用户端 Gin 引擎、挂载公共与产品维护拦截中间件并注册路由。
package server

import (
	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/httpmw"
	api "project.com/services/api/api"
	v1 "project.com/services/api/api/v1"
)

// New 创建用户端 Gin engine，并装配可信代理、产品解析、维护拦截、鉴权、设备解析、限流与传输加密中间件链。
func New(
	config *conf.Configs,
	health *httpmw.Health,
	middleware *httpmw.Middleware,
	servers *v1.Servers,
	productResolver *httpmw.ProductResolverMiddleware,
	maintenance *httpmw.ProductMaintenanceMiddleware,
	optionalAuth *httpmw.OptionalUserAuthMiddleware,
	deviceResolver *httpmw.DeviceResolverMiddleware,
	rateLimiter *httpmw.RateLimitMiddleware,
	cryptoTransport *httpmw.CryptoTransportMiddleware,
) *gin.Engine {
	engine := gin.New()
	if config != nil {
		_ = httpmw.SetTrustedProxies(engine, config.Server.Http.TrustedProxies)
	}
	engine.Use(middleware.Common()...)
	var middlewares api.RouteMiddlewares
	if productResolver != nil {
		middlewares.ResolveProduct = productResolver.Handler()
	}
	if maintenance != nil {
		middlewares.CheckMaintenance = maintenance.Handler()
	}
	if optionalAuth != nil {
		middlewares.InternalOnlyAuth = optionalAuth.InternalOnlyHandler()
		middlewares.OptionalUserAuth = optionalAuth.Handler()
	}
	if deviceResolver != nil {
		middlewares.ResolveDevice = deviceResolver.Handler()
	}
	if rateLimiter != nil {
		middlewares.RateLimit = rateLimiter.Handler()
	}
	if cryptoTransport != nil {
		middlewares.CryptoTransport = cryptoTransport.Handler()
	}
	middlewares.RequireUserAuth = httpmw.RequireUserAuth()
	api.RegisterRoutes(engine, health, servers, middlewares)
	return engine
}
