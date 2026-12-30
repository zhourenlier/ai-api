// Package repository 负责用户端产品子库访问编排、主库窄接口适配与错误分类。
package repository

import "github.com/google/wire"

// ProviderSet 聚合用户端仓储供 Wire 依赖注入使用。
var ProviderSet = wire.NewSet(
	NewUserRepository,
	NewSettingRepository,
	NewUserSessionRepository,
	NewUserAuthStateLoader,
	NewOAuthRepository,
	NewPlanRepository,
	NewCouponRepository,
	NewMembershipRepository,
	NewOrderRepository,
	NewPointRepository,
)
