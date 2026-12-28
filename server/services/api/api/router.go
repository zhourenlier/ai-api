// Package api 负责按 OpenAPI 契约组织用户端路由分组与中间件挂载顺序。
package api

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	v1 "project.com/services/api/api/v1"
)

// RouteMiddlewares 聚合用户端业务路由所需的保护中间件链（产品解析、维护拦截、可选用户/内部鉴权、设备解析、传输加密、强制鉴权）。
type RouteMiddlewares struct {
	ResolveProduct   gin.HandlerFunc
	CheckMaintenance gin.HandlerFunc
	OptionalUserAuth gin.HandlerFunc
	ResolveDevice    gin.HandlerFunc
	CryptoTransport  gin.HandlerFunc
	RequireUserAuth  gin.HandlerFunc
}

// RegisterRoutes 注册用户端健康检查及受 ResolveProduct -> CheckProductMaintenance -> OptionalUserAuth -> ResolveDevice 保护的业务路由。
func RegisterRoutes(
	router *gin.Engine,
	health *httpmw.Health,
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
	if servers.Crypto != nil {
		router.GET("/api/v1/crypto/public-key", servers.Crypto.GetPublicKey)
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
	if middlewares.CryptoTransport != nil {
		apiV1.Use(middlewares.CryptoTransport)
	}
	requireAuth := middlewares.RequireUserAuth
	if requireAuth == nil {
		requireAuth = httpmw.RequireUserAuth()
	}
	if servers.AuthConfig != nil {
		apiV1.GET("/auth/config", servers.AuthConfig.GetConfig)
	}
	if servers.OAuth != nil {
		apiV1.POST("/auth/oauth/authorize", servers.OAuth.AuthorizeLogin)
		apiV1.POST("/auth/oauth/callback", servers.OAuth.CallbackLogin)
		apiV1.POST("/auth/oauth/miniapp/login", servers.OAuth.MiniAppLogin)
		apiV1.GET("/users/me/oauth-bindings", requireAuth, servers.OAuth.ListMyBindings)
		apiV1.POST("/users/me/oauth-bindings/authorize", requireAuth, servers.OAuth.AuthorizeBind)
		apiV1.POST("/users/me/oauth-bindings/callback", requireAuth, servers.OAuth.CallbackBind)
		apiV1.POST("/users/me/oauth-bindings/miniapp", requireAuth, servers.OAuth.MiniAppBind)
		apiV1.POST("/users/me/oauth-bindings/unbind", requireAuth, servers.OAuth.Unbind)
	}
	if servers.Captcha != nil {
		apiV1.POST("/captcha/slide", servers.Captcha.CreateSlide)
		apiV1.POST("/captcha/slide/verify", servers.Captcha.VerifySlide)
	}
	if servers.Sms != nil {
		apiV1.POST("/sms/send", servers.Sms.Send)
	}
	if servers.Email != nil {
		apiV1.POST("/email/send", servers.Email.Send)
	}
	if servers.User != nil {
		apiV1.POST("/users", servers.User.Register)
		apiV1.POST("/users/login", servers.User.Login)
		apiV1.POST("/users/login/phone", servers.User.LoginByPhone)
		apiV1.POST("/users/login/email", servers.User.LoginByEmail)
		apiV1.POST("/users/token/refresh", servers.User.RefreshToken)
		apiV1.POST("/users/logout", requireAuth, servers.User.Logout)
		apiV1.GET("/users/me", requireAuth, servers.User.Me)
		apiV1.PATCH("/users/me", requireAuth, servers.User.UpdateProfile)
		apiV1.POST("/users/me/email/bind", requireAuth, servers.User.BindEmail)
		apiV1.POST("/users/me/password", requireAuth, servers.User.ChangePassword)
		apiV1.POST("/users/me/cancel", requireAuth, servers.User.CancelSelf)
		apiV1.GET("/users/:id", requireAuth, servers.User.Get)
	}
	if servers.Event != nil {
		apiV1.POST("/events/report", servers.Event.Report)
	}
	if servers.Storage != nil {
		apiV1.POST("/storage/upload-sign", requireAuth, servers.Storage.CreateUploadSign)
	}
	if servers.Plan != nil {
		apiV1.GET("/plans", servers.Plan.List)
		apiV1.GET("/plans/:id", servers.Plan.Get)
	}
	if servers.Coupon != nil {
		apiV1.GET("/coupons", servers.Coupon.ListPublic)
		apiV1.POST("/coupons/:id/claim", requireAuth, servers.Coupon.Claim)
		apiV1.POST("/coupons/redeem", requireAuth, servers.Coupon.Redeem)
		apiV1.GET("/users/me/coupons", requireAuth, servers.Coupon.ListMyCoupons)
	}
	if servers.Membership != nil {
		apiV1.GET("/users/me/membership", requireAuth, servers.Membership.Me)
		apiV1.GET("/users/me/membership-grants", requireAuth, servers.Membership.ListMyGrants)
	}
	if servers.Order != nil {
		apiV1.POST("/orders/preview", requireAuth, servers.Order.Preview)
		apiV1.POST("/orders", requireAuth, servers.Order.Create)
		apiV1.GET("/orders/checkout", servers.Order.CheckoutSummary)
		apiV1.POST("/orders/pay/initiate", servers.Order.InitiatePay)
		apiV1.POST("/orders/pay/sync", servers.Order.SyncPay)
		apiV1.POST("/orders/pay/coupon", requireAuth, servers.Order.PayByCoupon)
		apiV1.GET("/orders", requireAuth, servers.Order.List)
		apiV1.GET("/orders/detail", requireAuth, servers.Order.Detail)
	}
	apiV1.POST("/batch/query", v1.NewBatchQueryHandler(router))
}
