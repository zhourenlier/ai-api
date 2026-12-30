package v1

import (
	"context"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
)

// MembershipService 定义用户端查询个人实时会员摘要与授权记录的窄业务接口。
type MembershipService interface {
	GetMyMembership(ctx context.Context, target model.ProductTarget, userID int) (model.ClientMembershipSummary, error)
	ListMyGrants(ctx context.Context, target model.ProductTarget, userID, page, pageSize int) ([]model.ClientMembershipGrant, int, error)
}

// MembershipServer 处理用户端查询个人实时会员状态与授权记录 HTTP 接口。
type MembershipServer struct {
	memberships MembershipService
}

// NewMembershipServer 创建用户端会员 HTTP Handler。
func NewMembershipServer(memberships MembershipService) *MembershipServer {
	return &MembershipServer{memberships: memberships}
}

// Me 查询当前登录用户的实时会员摘要（含永久/定期判定与惰性降级）。
func (s *MembershipServer) Me(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	summary, err := s.memberships.GetMyMembership(ctx.Request.Context(), prod, principal.UserID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, summary, "membership loaded")
}

// ListMyGrants 分页查询当前登录用户的会员套餐版本授权历史。
func (s *MembershipServer) ListMyGrants(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	page, pageSize := httpx.ParsePage(ctx)
	items, total, err := s.memberships.ListMyGrants(ctx.Request.Context(), prod, principal.UserID, page, pageSize)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, httpx.PageResponse[model.ClientMembershipGrant]{
		Items: items, Total: total, Page: page, PageSize: pageSize,
	}, "membership grants loaded")
}
