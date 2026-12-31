// Package api 负责按 OpenAPI 契约与授权级别组织用户端路由分组及中间件挂载顺序。
package api

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	v1 "project.com/services/api/api/v1"
)

// RouteMiddlewares 聚合用户端业务路由所需的保护中间件链（产品解析、维护拦截、内部/可选/强制鉴权、设备解析与传输加密）。
type RouteMiddlewares struct {
	ResolveProduct   gin.HandlerFunc
	CheckMaintenance gin.HandlerFunc
	InternalOnlyAuth gin.HandlerFunc
	OptionalUserAuth gin.HandlerFunc
	ResolveDevice    gin.HandlerFunc
	RateLimit        gin.HandlerFunc
	CryptoTransport  gin.HandlerFunc
	RequireUserAuth  gin.HandlerFunc
}

// RegisterRoutes 按系统免产品公开、产品无需授权、产品可选授权与产品必须授权四层边界注册用户端全部路由。
func RegisterRoutes(
	router *gin.Engine,
	health *httpmw.Health,
	servers *v1.Servers,
	middlewares RouteMiddlewares,
) {
	registerSystemPublicRoutes(router, health, servers)
	if servers == nil {
		return
	}

	apiV1 := router.Group("/api/v1")
	applyMiddlewares(apiV1, middlewares.ResolveProduct, middlewares.CheckMaintenance)

	registerPublicRoutes(apiV1, servers, middlewares)
	registerOptionalAuthRoutes(apiV1, router, servers, middlewares)
	registerRequiredAuthRoutes(apiV1, servers, middlewares)
}

// registerSystemPublicRoutes 注册免 X-Product-Key 校验的系统级公开路由（健康检查与传输加密公钥）。
func registerSystemPublicRoutes(router *gin.Engine, health *httpmw.Health, servers *v1.Servers) {
	healthHandler := func(ctx *gin.Context) {
		httpx.Success(ctx, struct {
			Service string `json:"service"`
		}{Service: health.Service()}, "service is healthy")
	}
	router.GET("/health", healthHandler)
	router.GET("/api/v1/health", healthHandler)

	if servers != nil && servers.Crypto != nil {
		router.GET("/api/v1/crypto/public-key", servers.Crypto.GetPublicKey)
	}
}

// registerPublicRoutes 注册无需客户端用户登录授权的公开业务路由，仅对显式 sysKey 执行内部鉴权与黑名单审计。
func registerPublicRoutes(base *gin.RouterGroup, servers *v1.Servers, middlewares RouteMiddlewares) {
	publicGroup := base.Group("")
	applyMiddlewares(
		publicGroup,
		middlewares.InternalOnlyAuth,
		middlewares.ResolveDevice,
		middlewares.RateLimit,
		middlewares.CryptoTransport,
	)

	if servers.AuthConfig != nil {
		publicGroup.GET("/auth/config", servers.AuthConfig.GetConfig)
	}
	if servers.Captcha != nil {
		publicGroup.POST("/captcha/slide", servers.Captcha.CreateSlide)
		publicGroup.POST("/captcha/slide/verify", servers.Captcha.VerifySlide)
	}
	if servers.User != nil {
		publicGroup.POST("/users", servers.User.Register)
		publicGroup.POST("/users/login", servers.User.Login)
		publicGroup.POST("/users/login/phone", servers.User.LoginByPhone)
		publicGroup.POST("/users/login/email", servers.User.LoginByEmail)
		publicGroup.POST("/users/token/refresh", servers.User.RefreshToken)
	}
	if servers.OAuth != nil {
		publicGroup.POST("/auth/oauth/authorize", servers.OAuth.AuthorizeLogin)
		publicGroup.POST("/auth/oauth/callback", servers.OAuth.CallbackLogin)
		publicGroup.POST("/auth/oauth/miniapp/login", servers.OAuth.MiniAppLogin)
	}
	if servers.Plan != nil {
		publicGroup.GET("/plans", servers.Plan.List)
		publicGroup.GET("/plans/:id", servers.Plan.Get)
	}
	if servers.Coupon != nil {
		publicGroup.GET("/coupons", servers.Coupon.ListPublic)
	}
}

// registerOptionalAuthRoutes 注册支持匿名访问、携带合法登录态或 sysKey 时自动增强上下文的可选授权路由。
func registerOptionalAuthRoutes(
	base *gin.RouterGroup,
	router *gin.Engine,
	servers *v1.Servers,
	middlewares RouteMiddlewares,
) {
	optionalGroup := base.Group("")
	applyMiddlewares(
		optionalGroup,
		middlewares.OptionalUserAuth,
		middlewares.ResolveDevice,
		middlewares.RateLimit,
		middlewares.CryptoTransport,
	)

	if servers.Sms != nil {
		optionalGroup.POST("/sms/send", servers.Sms.Send)
	}
	if servers.Email != nil {
		optionalGroup.POST("/email/send", servers.Email.Send)
	}
	if servers.Event != nil {
		optionalGroup.POST("/events/report", servers.Event.Report)
	}
	if servers.Order != nil {
		optionalGroup.GET("/orders/checkout", servers.Order.CheckoutSummary)
		optionalGroup.POST("/orders/pay/initiate", servers.Order.InitiatePay)
		optionalGroup.POST("/orders/pay/sync", servers.Order.SyncPay)
	}
	optionalGroup.POST("/batch/query", v1.NewBatchQueryHandler(router))
}

// registerRequiredAuthRoutes 注册必须通过用户登录或合法 sysKey 鉴权的受保护业务路由，组级统一前置 RequireUserAuth。
func registerRequiredAuthRoutes(base *gin.RouterGroup, servers *v1.Servers, middlewares RouteMiddlewares) {
	requireAuth := middlewares.RequireUserAuth
	if requireAuth == nil {
		requireAuth = httpmw.RequireUserAuth()
	}

	requiredGroup := base.Group("")
	applyMiddlewares(
		requiredGroup,
		middlewares.OptionalUserAuth,
		requireAuth,
		middlewares.ResolveDevice,
		middlewares.RateLimit,
		middlewares.CryptoTransport,
	)

	if servers.User != nil {
		requiredGroup.POST("/users/logout", servers.User.Logout)
		requiredGroup.GET("/users/me", servers.User.Me)
		requiredGroup.PATCH("/users/me", servers.User.UpdateProfile)
		requiredGroup.POST("/users/me/email/bind", servers.User.BindEmail)
		requiredGroup.POST("/users/me/password", servers.User.ChangePassword)
		requiredGroup.POST("/users/me/cancel", servers.User.CancelSelf)
		requiredGroup.GET("/users/:id", servers.User.Get)
	}
	if servers.OAuth != nil {
		requiredGroup.GET("/users/me/oauth-bindings", servers.OAuth.ListMyBindings)
		requiredGroup.POST("/users/me/oauth-bindings/authorize", servers.OAuth.AuthorizeBind)
		requiredGroup.POST("/users/me/oauth-bindings/callback", servers.OAuth.CallbackBind)
		requiredGroup.POST("/users/me/oauth-bindings/miniapp", servers.OAuth.MiniAppBind)
		requiredGroup.POST("/users/me/oauth-bindings/unbind", servers.OAuth.Unbind)
	}
	if servers.Storage != nil {
		requiredGroup.POST("/storage/upload-sign", servers.Storage.CreateUploadSign)
	}
	if servers.Coupon != nil {
		requiredGroup.POST("/coupons/:id/claim", servers.Coupon.Claim)
		requiredGroup.POST("/coupons/redeem", servers.Coupon.Redeem)
		requiredGroup.GET("/users/me/coupons", servers.Coupon.ListMyCoupons)
	}
	if servers.Membership != nil {
		requiredGroup.GET("/users/me/membership", servers.Membership.Me)
		requiredGroup.GET("/users/me/membership-grants", servers.Membership.ListMyGrants)
	}
	if servers.Order != nil {
		requiredGroup.POST("/orders/preview", servers.Order.Preview)
		requiredGroup.POST("/orders", servers.Order.Create)
		requiredGroup.POST("/orders/pay/coupon", servers.Order.PayByCoupon)
		requiredGroup.GET("/orders", servers.Order.List)
		requiredGroup.GET("/orders/detail", servers.Order.Detail)
	}
	if servers.Point != nil {
		requiredGroup.GET("/users/me/points", servers.Point.MySummary)
		requiredGroup.GET("/users/me/point-logs", servers.Point.ListMyLogs)
		internalOnly := httpmw.RequireInternalSysKey()
		requiredGroup.POST("/points/deduct", internalOnly, servers.Point.Deduct)
		requiredGroup.POST("/points/refund", internalOnly, servers.Point.Refund)
		requiredGroup.POST("/points/grant", internalOnly, servers.Point.Grant)
		requiredGroup.POST("/points/freeze", internalOnly, servers.Point.Freeze)
		requiredGroup.POST("/points/settle", internalOnly, servers.Point.Settle)
		requiredGroup.POST("/points/unfreeze", internalOnly, servers.Point.Unfreeze)
		requiredGroup.GET("/points/ops", internalOnly, servers.Point.GetOp)
	}
}

// applyMiddlewares 过滤空中间件并按声明顺序依次挂载至目标路由组。
func applyMiddlewares(group *gin.RouterGroup, handlers ...gin.HandlerFunc) {
	for _, handler := range handlers {
		if handler != nil {
			group.Use(handler)
		}
	}
}
