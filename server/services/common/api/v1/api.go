// Package v1 实现公共网关服务的轻量支付页、第三方回调与 OAuth 回跳 HTTP 处理器。
package v1

import (
	"context"

	"github.com/google/wire"
	commonmodel "project.com/services/common/model"
)

// WebhookService 定义第三方支付与退款异步通知处理用例接口。
type WebhookService interface {
	HandlePaymentNotify(ctx context.Context, req commonmodel.WebhookNotifyRequest) (commonmodel.WebhookNotifyResult, error)
}

// Servers 聚合公共网关服务的全部 HTTP 处理器实例。
type Servers struct {
	CheckoutPage  *CheckoutPageHandler
	Webhook       *WebhookHandler
	OAuthCallback *OAuthCallbackHandler
}

// NewServers 组装公共网关服务处理器集合。
func NewServers(
	checkoutPage *CheckoutPageHandler,
	webhook *WebhookHandler,
	oauthCallback *OAuthCallbackHandler,
) *Servers {
	return &Servers{
		CheckoutPage:  checkoutPage,
		Webhook:       webhook,
		OAuthCallback: oauthCallback,
	}
}

// ProviderSet 暴露 common 服务 HTTP Handler 层 Wire 依赖注入集合。
var ProviderSet = wire.NewSet(
	NewCheckoutPageHandler,
	NewWebhookHandler,
	NewOAuthCallbackHandler,
	NewServers,
)
