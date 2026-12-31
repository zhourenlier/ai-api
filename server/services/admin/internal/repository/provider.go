// Package repository 负责管理端数据访问编排、Ent 实体映射与错误分类。
package repository

import "github.com/google/wire"

// ProviderSet 聚合管理端全部模块仓储与跨层窄接口适配器。
var ProviderSet = wire.NewSet(
	NewAuthRepository,
	NewAdminRepository,
	NewAdminGroupRepository,
	NewPermissionRepository,
	NewAuditLogRepository,
	NewBootstrapRepository,
	NewProductRepository,
	NewMaintenanceNoticeRepository,
	NewProductUserRepository,
	NewProductSettingRepository,
	NewSourceRepository,
	NewOAuthAppRepository,
	NewPlanRepository,
	NewSMSRepository,
	NewDashboardRepository,
)
