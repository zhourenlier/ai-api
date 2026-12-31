package v1

import (
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/admin/api/v1/httpkit"
	"project.com/services/admin/model"
)

const auditTargetIDKey = httpkit.AuditTargetIDKey

type principalResponse struct {
	ID                 int      `json:"id"`
	Username           string   `json:"username"`
	DisplayName        string   `json:"displayName"`
	TotpEnabled        bool     `json:"totpEnabled"`
	PasswordExpired    bool     `json:"passwordExpired"`
	PasswordAgeDays    int      `json:"passwordAgeDays"`
	PasswordMaxAgeDays int      `json:"passwordMaxAgeDays"`
	AllProducts        bool     `json:"allProducts"`
	AllowedProductIDs  []int    `json:"allowedProductIds"`
	Permissions        []string `json:"permissions"`
}

type groupReferenceResponse struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	IsRoot bool   `json:"isRoot"`
}

type adminResponse struct {
	ID                int                      `json:"id"`
	Username          string                   `json:"username"`
	DisplayName       string                   `json:"displayName"`
	Status            int                      `json:"status"`
	IsRoot            bool                     `json:"isRoot"`
	TotpEnabled       bool                     `json:"totpEnabled"`
	Locked            bool                     `json:"locked"`
	PasswordChangedAt *time.Time               `json:"passwordChangedAt,omitempty"`
	GroupIDs          []int                    `json:"groupIds"`
	Groups            []groupReferenceResponse `json:"groups"`
	CreatedAt         time.Time                `json:"createdAt"`
}

type groupResponse struct {
	ID              int       `json:"id"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	IsRoot          bool      `json:"isRoot"`
	AllProducts     bool      `json:"allProducts"`
	ProductIDs      []int     `json:"productIds"`
	PermissionCodes []string  `json:"permissionCodes"`
	AdminCount      int       `json:"adminCount"`
	CreatedAt       time.Time `json:"createdAt"`
}

type permissionResponse struct {
	ID     int    `json:"id"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Module string `json:"module"`
}

type operationLogResponse struct {
	ID             int       `json:"id"`
	AdminID        *int      `json:"admin_id,omitempty"`
	ActorUsername  string    `json:"actor_username"`
	PermissionCode string    `json:"permission_code"`
	Action         string    `json:"action"`
	TargetType     string    `json:"target_type"`
	TargetID       string    `json:"target_id"`
	RequestID      string    `json:"request_id"`
	IP             string    `json:"ip"`
	UserAgent      string    `json:"user_agent"`
	Result         string    `json:"result"`
	ErrorCode      string    `json:"error_code"`
	DurationMS     int64     `json:"duration_ms"`
	ChangeSummary  string    `json:"change_summary"`
	CreatedAt      time.Time `json:"created_at"`
}

type loginLogResponse struct {
	ID        int       `json:"id"`
	AdminID   *int      `json:"admin_id,omitempty"`
	Username  string    `json:"username"`
	Event     string    `json:"event"`
	Result    string    `json:"result"`
	Reason    string    `json:"reason"`
	RequestID string    `json:"request_id"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"user_agent"`
	CreatedAt time.Time `json:"created_at"`
}

type pageResponse[T any] = httpx.PageResponse[T]

// writeError 将领域错误类型映射为统一 HTTP 响应。
func writeError(ctx *gin.Context, err error) {
	httpkit.WriteError(ctx, err)
}

// meta 提取请求追踪与来源信息用于认证和审计记录。
func meta(ctx *gin.Context) model.RequestMeta {
	return httpkit.RequestMeta(ctx)
}

// id 解析路由中的数值标识，非法值保持原有按不存在处理的行为。
func id(ctx *gin.Context) int { return httpx.ParsePathID(ctx) }

// page 解析并限制分页参数，避免无界列表查询。
func page(ctx *gin.Context) model.Page {
	return httpkit.ParsePage(ctx)
}

// principalView 将领域主体转换为稳定且排序后的 HTTP 响应。
func principalView(value model.Principal) principalResponse {
	permissions := make([]string, 0, len(value.Permissions))
	for permission := range value.Permissions {
		permissions = append(permissions, permission)
	}
	sort.Strings(permissions)
	allowedProducts := value.AllowedProductIDSlice()
	if allowedProducts == nil {
		allowedProducts = []int{}
	}
	return principalResponse{
		ID:                 value.AdminID,
		Username:           value.Username,
		DisplayName:        value.DisplayName,
		TotpEnabled:        value.TOTPEnabled,
		PasswordExpired:    value.PasswordExpired,
		PasswordAgeDays:    value.PasswordAgeDays,
		PasswordMaxAgeDays: value.PasswordMaxAgeDays,
		AllProducts:        value.AllProducts,
		AllowedProductIDs:  allowedProducts,
		Permissions:        permissions,
	}
}

// adminView 将领域管理员转换为不含密码哈希的 HTTP 响应。
func adminView(item model.Admin) adminResponse {
	groups := make([]groupReferenceResponse, 0, len(item.Groups))
	groupIDs := make([]int, 0, len(item.Groups))
	for _, group := range item.Groups {
		groups = append(groups, groupReferenceResponse{ID: group.ID, Name: group.Name, IsRoot: group.IsRoot})
		groupIDs = append(groupIDs, group.ID)
	}
	return adminResponse{
		ID:                item.ID,
		Username:          item.Username,
		DisplayName:       item.DisplayName,
		Status:            item.Status,
		IsRoot:            item.IsRoot,
		TotpEnabled:       item.TOTPEnabled,
		Locked:            item.Locked,
		PasswordChangedAt: item.PasswordChangedAt,
		GroupIDs:          groupIDs,
		Groups:            groups,
		CreatedAt:         item.CreatedAt,
	}
}

// adminViews 批量转换管理员响应。
func adminViews(items []model.Admin) []adminResponse {
	result := make([]adminResponse, 0, len(items))
	for _, item := range items {
		result = append(result, adminView(item))
	}
	return result
}

// groupView 将领域管理员组转换为权限码与产品范围有序的 HTTP 响应。
func groupView(item model.Group) groupResponse {
	permissions := append([]string(nil), item.PermissionCodes...)
	sort.Strings(permissions)
	productIDs := append([]int(nil), item.ProductIDs...)
	if productIDs == nil {
		productIDs = []int{}
	}
	sort.Ints(productIDs)
	return groupResponse{
		ID:              item.ID,
		Name:            item.Name,
		Description:     item.Description,
		IsRoot:          item.IsRoot,
		AllProducts:     item.AllProducts,
		ProductIDs:      productIDs,
		PermissionCodes: permissions,
		AdminCount:      item.AdminCount,
		CreatedAt:       item.CreatedAt,
	}
}

// groupViews 批量转换管理员组响应。
func groupViews(items []model.Group) []groupResponse {
	result := make([]groupResponse, 0, len(items))
	for _, item := range items {
		result = append(result, groupView(item))
	}
	return result
}

// permissionViews 批量转换权限目录响应。
func permissionViews(items []model.Permission) []permissionResponse {
	result := make([]permissionResponse, 0, len(items))
	for _, item := range items {
		result = append(result, permissionResponse{ID: item.ID, Code: item.Code, Name: item.Name, Module: item.Module})
	}
	return result
}

// operationLogView 将领域操作日志转换为显式 HTTP 响应。
func operationLogView(item model.OperationLog) operationLogResponse {
	return operationLogResponse{ID: item.ID, AdminID: item.AdminID, ActorUsername: item.ActorUsername, PermissionCode: item.PermissionCode, Action: item.Action, TargetType: item.TargetType, TargetID: item.TargetID, RequestID: item.RequestID, IP: item.IP, UserAgent: item.UserAgent, Result: item.Result, ErrorCode: item.ErrorCode, DurationMS: item.DurationMS, ChangeSummary: item.ChangeSummary, CreatedAt: item.CreatedAt}
}

// operationLogViews 批量转换操作日志响应。
func operationLogViews(items []model.OperationLog) []operationLogResponse {
	result := make([]operationLogResponse, 0, len(items))
	for _, item := range items {
		result = append(result, operationLogView(item))
	}
	return result
}

// loginLogViews 批量转换登录日志响应。
func loginLogViews(items []model.LoginLog) []loginLogResponse {
	result := make([]loginLogResponse, 0, len(items))
	for _, item := range items {
		result = append(result, loginLogResponse{ID: item.ID, AdminID: item.AdminID, Username: item.Username, Event: item.Event, Result: item.Result, Reason: item.Reason, RequestID: item.RequestID, IP: item.IP, UserAgent: item.UserAgent, CreatedAt: item.CreatedAt})
	}
	return result
}
