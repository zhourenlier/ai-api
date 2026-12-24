// Package server 负责创建用户端 Gin 引擎、挂载公共与产品维护拦截中间件并注册路由。
package server

import (
	"github.com/gin-gonic/gin"
	"project.com/conf"
	api "project.com/services/api/api"
	v1 "project.com/services/api/api/v1"
	"project.com/services/common"
)

// New 创建用户端 Gin engine，并按 ResolveProduct -> CheckProductMaintenance -> OptionalUserAuth -> ResolveDevice -> CryptoTransport 顺序挂载业务路由保护链。
func New(
	config *conf.Configs,
	health *common.Health,
	middleware *common.Middleware,
	servers *v1.Servers,
	productResolver *common.ProductResolverMiddleware,
	maintenance *common.ProductMaintenanceMiddleware,
	optionalAuth *common.OptionalUserAuthMiddleware,
	deviceResolver *common.DeviceResolverMiddleware,
	cryptoTransport *common.CryptoTransportMiddleware,
) *gin.Engine {
	engine := gin.New()
	engine.Use(middleware.Common()...)
	var middlewares api.RouteMiddlewares
	if productResolver != nil {
		middlewares.ResolveProduct = productResolver.Handler()
	}
	if maintenance != nil {
		middlewares.CheckMaintenance = maintenance.Handler()
	}
	if optionalAuth != nil {
		middlewares.OptionalUserAuth = optionalAuth.Handler()
	}
	if deviceResolver != nil {
		middlewares.ResolveDevice = deviceResolver.Handler()
	}
	if cryptoTransport != nil {
		middlewares.CryptoTransport = cryptoTransport.Handler()
	}
	middlewares.RequireUserAuth = common.RequireUserAuth()
	api.RegisterRoutes(engine, health, servers, middlewares)
	return engine
}
