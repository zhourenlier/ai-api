// Package commerce 承载管理端优惠券、会员授权、订单退款与异步回调监控的核心业务用例。
package commerce

import (
	"context"

	"github.com/google/wire"
	"project.com/pkg/messaging"
)

// EventPublisher 定义管理端商业化用例向 RabbitMQ（带主库 Outbox 兜底）投递产品事件的窄接口。
type EventPublisher interface {
	Publish(ctx context.Context, event messaging.Event, queueMode, productKey string) error
}

// ProviderSet 聚合管理端商业化子包业务用例构造器供 Wire 注入。
var ProviderSet = wire.NewSet(
	NewCouponUsecase,
	NewMembershipUsecase,
	NewOrderUsecase,
	NewPaymentAccountUsecase,
	NewPointUsecase,
)
