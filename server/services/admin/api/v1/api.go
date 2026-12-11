package v1

import (
	"github.com/google/wire"
	"project.com/services/admin/model"
)

type Servers struct {
	Auth       *AuthServer
	Admin      *AdminServer
	AdminGroup *AdminGroupServer
	Permission *PermissionServer
	AuditLog   *AuditLogServer
}

// NewServers 聚合所有管理端模块 Handler 供路由注册。
func NewServers(auth *AuthServer, admin *AdminServer, adminGroup *AdminGroupServer, permission *PermissionServer, auditLog *AuditLogServer) *Servers {
	return &Servers{Auth: auth, Admin: admin, AdminGroup: adminGroup, Permission: permission, AuditLog: auditLog}
}

var ProviderSet = wire.NewSet(
	NewAuthServer,
	NewAdminServer,
	NewAdminGroupServer,
	NewPermissionServer,
	NewAuditLogServer,
	NewServers,
)

// principal 从认证中间件写入的上下文读取当前管理员主体。
func principal(ctx interface{ Get(string) (any, bool) }) model.Principal {
	value, _ := ctx.Get(model.PrincipalContextKey)
	principal, _ := value.(model.Principal)
	return principal
}
