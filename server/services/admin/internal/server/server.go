// Package server 负责创建管理端 Gin 引擎、装配服务级中间件并注册路由。
package server

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/httpmw"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	adminapi "project.com/services/admin/api"
	v1 "project.com/services/admin/api/v1"
	"project.com/services/admin/api/v1/httpkit"
)

// New 创建管理端 Gin engine，并按顺序挂载可信代理、公共、审计、认证、限流、产品上下文解析与路由能力。
func New(
	config *conf.Configs,
	health *httpmw.Health,
	middleware *httpmw.Middleware,
	servers *v1.Servers,
	auth *AuthMiddleware,
	productResolver *httpmw.ProductResolverMiddleware,
	limiter redisx.RateLimiter,
	metrics *observability.Metrics,
	logger *slog.Logger,
) *gin.Engine {
	engine := gin.New()
	if config != nil {
		_ = httpmw.SetTrustedProxies(engine, config.Admin.Http.TrustedProxies)
	}
	engine.Use(middleware.Common()...)
	engine.Use(auth.WriteTelemetry())
	var resolveHandler gin.HandlerFunc
	if productResolver != nil {
		resolveHandler = productResolver.Handler()
	}
	rateLimitMW := httpmw.NewRateLimitMiddlewareWithOptions(config, limiter, metrics, logger, httpmw.RateLimitMiddlewareOptions{
		AdminIDExtractor: func(ctx *gin.Context) int {
			return httpkit.CurrentPrincipal(ctx).AdminID
		},
	})
	adminapi.RegisterRoutes(engine, health, servers, adminapi.RouteMiddlewares{
		Authenticate:      auth.Authenticate(),
		Authorize:         auth.Authorize,
		Audit:             auth.Audit,
		ResolveProduct:    resolveHandler,
		CheckProductScope: auth.CheckProductScope(),
		RateLimit:         rateLimitMW.Handler(),
	})
	return engine
}
