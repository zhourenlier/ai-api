// Package biz 承载管理端核心业务用例，不依赖 Gin、Ent 或底层数据库实现。
package biz

import "github.com/google/wire"

// ProviderSet 聚合管理端全部业务用例供 Wire 依赖注入使用。
var ProviderSet = wire.NewSet(
	NewAuthUsecase,
	NewAdminUsecase,
	NewAdminGroupUsecase,
	NewPermissionUsecase,
	NewAuditLogUsecase,
	NewBootstrapUsecase,
	NewRetentionUsecase,
	NewProductUsecase,
	NewMaintenanceNoticeUsecase,
	NewProductUserUsecase,
	NewProductSettingUsecase,
	NewSourceUsecase,
	NewOAuthAppUsecase,
	NewPlanUsecase,
	NewSMSUsecase,
	NewDashboardUsecase,
)
