package repository

import "github.com/google/wire"

// ProviderSet assembles module-scoped repository facades only.
var ProviderSet = wire.NewSet(NewAuthRepository, NewAdminRepository, NewAdminGroupRepository, NewPermissionRepository, NewAuditLogRepository, NewBootstrapRepository)
