// Package commerce 承载用户端优惠券、实时会员与单套餐订单免付的核心业务用例。
package commerce

import "github.com/google/wire"

// ProviderSet 聚合用户端商业化子包业务用例构造器供 Wire 注入。
var ProviderSet = wire.NewSet(
	NewCouponUsecase,
	NewMembershipUsecase,
	NewOrderUsecase,
	NewPointUsecase,
)
