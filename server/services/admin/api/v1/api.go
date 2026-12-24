// Package v1 负责管理端 HTTP 请求绑定、上下文提取与响应 DTO 转换。
package v1

import (
	"github.com/google/wire"
	"project.com/services/admin/model"
)

// Servers 聚合管理端全部模块的 HTTP Handler 供路由层统一挂载。
type Servers struct {
	Auth              *AuthServer
	Admin             *AdminServer
	AdminGroup        *AdminGroupServer
	Permission        *PermissionServer
	AuditLog          *AuditLogServer
	Product           *ProductServer
	MaintenanceNotice *MaintenanceNoticeServer
	ProductUser       *ProductUserServer
	ProductSetting    *ProductSettingServer
	Source            *SourceServer
	Crypto            *CryptoServer
	OAuthApp          *OAuthAppServer
}

// NewServers 聚合所有管理端模块 Handler 供路由注册。
func NewServers(
	auth *AuthServer,
	admin *AdminServer,
	adminGroup *AdminGroupServer,
	permission *PermissionServer,
	auditLog *AuditLogServer,
	product *ProductServer,
	maintenance *MaintenanceNoticeServer,
	productUser *ProductUserServer,
	productSetting *ProductSettingServer,
	source *SourceServer,
	crypto *CryptoServer,
	oauthApp *OAuthAppServer,
) *Servers {
	return &Servers{
		Auth:              auth,
		Admin:             admin,
		AdminGroup:        adminGroup,
		Permission:        permission,
		AuditLog:          auditLog,
		Product:           product,
		MaintenanceNotice: maintenance,
		ProductUser:       productUser,
		ProductSetting:    productSetting,
		Source:            source,
		Crypto:            crypto,
		OAuthApp:          oauthApp,
	}
}

// ProviderSet 聚合管理端全部 HTTP Handler 构造器供 Wire 注入使用。
var ProviderSet = wire.NewSet(
	NewAuthServer,
	NewAdminServer,
	NewAdminGroupServer,
	NewPermissionServer,
	NewAuditLogServer,
	NewProductServer,
	NewMaintenanceNoticeServer,
	NewProductUserServer,
	NewProductSettingServer,
	NewSourceServer,
	NewCryptoServer,
	NewOAuthAppServer,
	NewServers,
)

// principal 从认证中间件写入的上下文读取当前管理员主体。
func principal(ctx interface{ Get(string) (any, bool) }) model.Principal {
	value, _ := ctx.Get(model.PrincipalContextKey)
	principal, _ := value.(model.Principal)
	return principal
}
