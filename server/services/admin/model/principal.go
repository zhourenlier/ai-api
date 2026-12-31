package model

import "sort"

// PrincipalContextKey 是在 Gin 上下文中保存当前已认证管理员主体的键名。
const PrincipalContextKey = "admin_principal"

// RequestMeta 封装管理端审计日志与登录记录所需的请求来源元信息。
type RequestMeta struct{ RequestID, IP, UserAgent string }

// Principal 表示已通过认证的管理员身份、安全状态、权限集合及产品数据访问范围。
type Principal struct {
	AdminID                          int
	Username, DisplayName, SessionID string
	TOTPEnabled                      bool
	PasswordExpired                  bool
	PasswordAgeDays                  int
	PasswordMaxAgeDays               int
	Permissions                      map[string]struct{}
	AllProducts                      bool
	AllowedProductIDs                map[int]struct{}
}

// Has 判断主体是否拥有指定权限。
func (p Principal) Has(permission string) bool {
	_, ok := p.Permissions[permission]
	return ok
}

// CanAccessProduct 判断管理员是否被授权访问指定产品 ID（全产品权限直接放行）。
func (p Principal) CanAccessProduct(productID int) bool {
	if p.AllProducts {
		return true
	}
	if productID <= 0 || len(p.AllowedProductIDs) == 0 {
		return false
	}
	_, ok := p.AllowedProductIDs[productID]
	return ok
}

// AllowedProductIDSlice 返回排序后的授权产品 ID 切片；当拥有全产品权限时返回 nil（表示不过滤）。
func (p Principal) AllowedProductIDSlice() []int {
	if p.AllProducts {
		return nil
	}
	ids := make([]int, 0, len(p.AllowedProductIDs))
	for id := range p.AllowedProductIDs {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}
