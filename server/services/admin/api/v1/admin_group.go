package v1

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
)

type AdminGroupServer struct{ groups AdminGroupService }

// NewAdminGroupServer 创建管理员组 HTTP Handler。
func NewAdminGroupServer(groups AdminGroupService) *AdminGroupServer {
	return &AdminGroupServer{groups: groups}
}

type groupRequest struct {
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	PermissionCodes []string `json:"permissionCodes"`
	AllProducts     *bool    `json:"allProducts"`
	ProductIDs      []int    `json:"productIds"`
}

// List 返回管理员组、权限和聚合管理员数量。
func (s *AdminGroupServer) List(ctx *gin.Context) {
	items, err := s.groups.List(ctx.Request.Context())
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct {
		Items []groupResponse `json:"items"`
	}{Items: groupViews(items)}, "ok")
}

// Create 创建管理员组，审计由路由中间件覆盖全部结果。
func (s *AdminGroupServer) Create(ctx *gin.Context) {
	var request groupRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		httpx.Failure(ctx, 400, "INVALID_REQUEST", "请求参数无效")
		return
	}
	item, err := s.groups.Create(ctx.Request.Context(), model.GroupInput{
		Name:            request.Name,
		Description:     request.Description,
		PermissionCodes: request.PermissionCodes,
		AllProducts:     request.AllProducts,
		ProductIDs:      request.ProductIDs,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconvID(item.ID))
	httpx.Success(ctx, groupView(*item), "创建成功")
}

// Update 更新管理员组，审计由路由中间件覆盖全部结果。
func (s *AdminGroupServer) Update(ctx *gin.Context) {
	var request groupRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		httpx.Failure(ctx, 400, "INVALID_REQUEST", "请求参数无效")
		return
	}
	item, err := s.groups.Update(ctx.Request.Context(), id(ctx), model.GroupInput{
		Name:            request.Name,
		Description:     request.Description,
		PermissionCodes: request.PermissionCodes,
		AllProducts:     request.AllProducts,
		ProductIDs:      request.ProductIDs,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, groupView(*item), "更新成功")
}

// Delete 删除管理员组，审计由路由中间件覆盖全部结果。
func (s *AdminGroupServer) Delete(ctx *gin.Context) {
	if err := s.groups.Delete(ctx.Request.Context(), id(ctx)); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "删除成功")
}
