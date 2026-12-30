// Package commerce 承载管理端优惠券、会员授权、订单退款与回调监控的产品子库仓储实现。
package commerce

import "github.com/google/wire"

// ProviderSet 聚合管理端商业化子包仓储构造器供 Wire 注入。
var ProviderSet = wire.NewSet(
	NewCouponRepository,
	NewMembershipRepository,
	NewOrderRepository,
	NewPaymentAccountRepository,
	NewPointRepository,
)
