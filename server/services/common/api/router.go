// Package api 负责按外部信任边界组织公共网关服务的健康探活、公开票据页与第三方签名回调路由。
package api

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	v1 "project.com/services/common/api/v1"
)

// RegisterRoutes 按健康探活、公开票据页及第三方签名回调三类外部信任边界注册公共网关路由。
func RegisterRoutes(router *gin.Engine, health *httpmw.Health, servers *v1.Servers) {
	registerHealthRoutes(router, health)
	if servers == nil {
		return
	}
	registerPublicPageRoutes(router, servers)
	registerWebhookRoutes(router, servers)
}

// registerHealthRoutes 注册公共网关服务的无鉴权健康探活路由。
func registerHealthRoutes(router *gin.Engine, health *httpmw.Health) {
	healthHandler := func(ctx *gin.Context) {
		httpx.Success(ctx, struct {
			Service string `json:"service"`
		}{Service: health.Service()}, "service is healthy")
	}
	router.GET("/health", healthHandler)
	router.GET("/common/v1/health", healthHandler)
}

// registerPublicPageRoutes 注册基于 URL 票据或 HMAC state 自验的跨产品公共页面与 OAuth 回跳桥路由。
func registerPublicPageRoutes(router *gin.Engine, servers *v1.Servers) {
	if servers.CheckoutPage != nil {
		router.GET("/pay/:product_key/:order_no", servers.CheckoutPage.Render)
	}
	if servers.OAuthCallback != nil {
		router.GET("/oauth/:provider/callback", servers.OAuthCallback.Bridge)
	}
}

// registerWebhookRoutes 注册基于第三方支付平台签名验真的异步支付与退款回调路由。
func registerWebhookRoutes(router *gin.Engine, servers *v1.Servers) {
	if servers.Webhook == nil {
		return
	}
	router.POST("/webhooks/:provider/notify/:account_code/:product_id", servers.Webhook.PaymentNotify)
	router.POST("/webhooks/:provider/notify/:account_code", servers.Webhook.PaymentNotify)
	router.POST("/webhooks/:provider/notify", servers.Webhook.PaymentNotify)
	router.POST("/webhooks/:provider/refund-notify/:account_code/:product_id", servers.Webhook.RefundNotify)
	router.POST("/webhooks/:provider/refund-notify/:account_code", servers.Webhook.RefundNotify)
	router.POST("/webhooks/:provider/refund-notify", servers.Webhook.RefundNotify)
}
