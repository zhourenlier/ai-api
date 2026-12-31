package model

// PrincipalContextKey 是在 Gin 上下文中保存当前已认证管理员主体的键名。
const PrincipalContextKey = "admin_principal"

// RequestMeta 封装管理端审计日志与登录记录所需的请求来源元信息。
type RequestMeta struct{ RequestID, IP, UserAgent string }

// Principal 表示已通过认证的管理员身份、安全状态及其权限集合。
type Principal struct {
	AdminID                          int
	Username, DisplayName, SessionID string
	TOTPEnabled                      bool
	PasswordExpired                  bool
	PasswordAgeDays                  int
	PasswordMaxAgeDays               int
	Permissions                      map[string]struct{}
}

// Has 判断主体是否拥有指定权限。
func (p Principal) Has(permission string) bool {
	_, ok := p.Permissions[permission]
	return ok
}
