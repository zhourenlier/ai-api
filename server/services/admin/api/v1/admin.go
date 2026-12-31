package v1

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
)

type AdminServer struct{ admins AdminService }

// NewAdminServer 创建管理员 HTTP Handler。
func NewAdminServer(admins AdminService) *AdminServer { return &AdminServer{admins: admins} }

type adminRequest struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
	Status      int    `json:"status"`
	GroupIDs    []int  `json:"groupIds"`
}

// List 绑定筛选参数并返回管理员分页列表。
func (s *AdminServer) List(ctx *gin.Context) {
	statusFilter, err := parseOptionalNonNegativeInt(ctx.Query("status"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_STATUS", "管理员状态筛选值必须为非负整数")
		return
	}
	current := page(ctx)
	items, total, err := s.admins.List(ctx.Request.Context(), ctx.Query("username"), statusFilter, current)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, pageResponse[adminResponse]{Items: adminViews(items), Total: total, Page: current.Page, PageSize: current.PageSize}, "ok")
}

// Get 返回指定管理员的脱敏表示。
func (s *AdminServer) Get(ctx *gin.Context) {
	item, err := s.admins.Get(ctx.Request.Context(), id(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, adminView(*item), "ok")
}

// Create 创建管理员，审计由路由中间件覆盖全部结果。
func (s *AdminServer) Create(ctx *gin.Context) {
	var request adminRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		httpx.Failure(ctx, 400, "INVALID_REQUEST", "请求参数无效")
		return
	}
	item, err := s.admins.Create(ctx.Request.Context(), model.AdminInput{Username: request.Username, DisplayName: request.DisplayName, Password: request.Password, Status: request.Status, GroupIDs: request.GroupIDs})
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconvID(item.ID))
	httpx.Success(ctx, adminView(*item), "创建成功")
}

// Update 更新管理员，审计由路由中间件覆盖全部结果。
func (s *AdminServer) Update(ctx *gin.Context) {
	var request adminRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		httpx.Failure(ctx, 400, "INVALID_REQUEST", "请求参数无效")
		return
	}
	item, err := s.admins.Update(ctx.Request.Context(), id(ctx), model.AdminInput{DisplayName: request.DisplayName, Status: request.Status, GroupIDs: request.GroupIDs})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, adminView(*item), "更新成功")
}

// Delete 逻辑删除管理员，审计由路由中间件覆盖全部结果。
func (s *AdminServer) Delete(ctx *gin.Context) {
	if err := s.admins.Delete(ctx.Request.Context(), id(ctx)); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "删除成功")
}

// ResetPassword 重置管理员密码，审计由路由中间件覆盖全部结果。
func (s *AdminServer) ResetPassword(ctx *gin.Context) {
	var request struct {
		Password string `json:"password"`
	}
	if err := ctx.ShouldBindJSON(&request); err != nil {
		httpx.Failure(ctx, 400, "INVALID_REQUEST", "请求参数无效")
		return
	}
	if err := s.admins.ResetPassword(ctx.Request.Context(), id(ctx), request.Password); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "密码已重置")
}

// ResetTOTP 重置普通管理员的两步验证绑定并使旧会话失效。
func (s *AdminServer) ResetTOTP(ctx *gin.Context) {
	if err := s.admins.ResetTOTP(ctx.Request.Context(), id(ctx)); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "两步验证已重置")
}

// Unlock 解除目标管理员的连续登录失败锁定状态。
func (s *AdminServer) Unlock(ctx *gin.Context) {
	if err := s.admins.Unlock(ctx.Request.Context(), id(ctx)); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "账号已解锁")
}

// strconvID 将新建资源标识转换为审计目标字符串。
func strconvID(id int) string { return strconv.Itoa(id) }
