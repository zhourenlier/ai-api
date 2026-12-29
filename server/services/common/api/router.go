// Package api 负责组织公共网关服务的健康检查、轻量支付页及第三方 Webhook 路由。
package api

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	v1 "project.com/services/common/api/v1"
)

// RegisterRoutes 注册公共网关服务的健康检查、轻量支付页面、第三方异步回调与预留 OAuth 回跳路由。
func RegisterRoutes(router *gin.Engine, health *httpmw.Health, servers *v1.Servers) {
	healthHandler := func(ctx *gin.Context) {
		httpx.Success(ctx, struct {
			Service string `json:"service"`
		}{Service: health.Service()}, "service is healthy")
	}
	router.GET("/health", healthHandler)
	router.GET("/common/v1/health", healthHandler)

	if servers == nil {
		return
	}
	if servers.CheckoutPage != nil {
		router.GET("/pay/:product_key/:order_no", servers.CheckoutPage.Render)
	}
	if servers.Webhook != nil {
		router.POST("/webhooks/:provider/notify/:account_code/:product_id", servers.Webhook.PaymentNotify)
		router.POST("/webhooks/:provider/notify/:account_code", servers.Webhook.PaymentNotify)
		router.POST("/webhooks/:provider/notify", servers.Webhook.PaymentNotify)
		router.POST("/webhooks/:provider/refund-notify/:account_code/:product_id", servers.Webhook.RefundNotify)
		router.POST("/webhooks/:provider/refund-notify/:account_code", servers.Webhook.RefundNotify)
		router.POST("/webhooks/:provider/refund-notify", servers.Webhook.RefundNotify)
	}
	if servers.OAuthCallback != nil {
		router.GET("/oauth/:provider/callback", servers.OAuthCallback.Bridge)
	}
}
