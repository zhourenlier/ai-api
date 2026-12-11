package v1

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
)

type PermissionServer struct{ permissions PermissionService }

// NewPermissionServer 创建权限目录 HTTP Handler。
func NewPermissionServer(permissions PermissionService) *PermissionServer {
	return &PermissionServer{permissions: permissions}
}

// List 返回受权限中间件保护的已发布权限目录。
func (s *PermissionServer) List(ctx *gin.Context) {
	items, err := s.permissions.List(ctx.Request.Context())
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct {
		Items []permissionResponse `json:"items"`
	}{Items: permissionViews(items)}, "ok")
}
