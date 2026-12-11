package biz

import "github.com/google/wire"

// ProviderSet assembles module-scoped Usecases only.
var ProviderSet = wire.NewSet(NewAuthUsecase, NewAdminUsecase, NewAdminGroupUsecase, NewPermissionUsecase, NewAuditLogUsecase, NewBootstrapUsecase, NewRetentionUsecase)
