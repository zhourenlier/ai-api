package commerce

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
)

// MembershipService 定义管理端查询用户会员状态、管理员手动授权与撤销回收的窄业务接口。
type MembershipService interface {
	GetUserMembership(ctx context.Context, productID, userID int) (model.UserMembership, error)
	ListGrants(ctx context.Context, productID int, filter model.MembershipGrantListFilter, page model.Page) ([]model.MembershipGrant, int, error)
	GrantByAdmin(ctx context.Context, productID int, input model.MembershipGrantCreateInput) (model.MembershipGrant, model.UserMembership, error)
	RevokeGrant(ctx context.Context, productID, grantID, operatorAdminID int, remark string) (model.UserMembership, error)
}

type adminUserMembershipResponse struct {
	UserID          int        `json:"userId"`
	IsMember        bool       `json:"isMember"`
	Status          int        `json:"status"`
	Version         int        `json:"version"`
	Level           int        `json:"level"`
	StartedAt       *time.Time `json:"startedAt,omitempty"`
	VersionExpireAt *time.Time `json:"versionExpireAt,omitempty"`
	ExpireAt        *time.Time `json:"expireAt,omitempty"`
	UpdatedAt       *time.Time `json:"updatedAt,omitempty"`
}

type adminMembershipGrantResponse struct {
	ID              int        `json:"id"`
	UserID          int        `json:"userId"`
	SourceType      int        `json:"sourceType"`
	OrderNo         string     `json:"orderNo"`
	PlanID          int        `json:"planId"`
	OperatorAdminID int        `json:"operatorAdminId"`
	Version         int        `json:"version"`
	IsLifetime      bool       `json:"isLifetime"`
	DurationUnit    string     `json:"durationUnit"`
	DurationValue   int        `json:"durationValue"`
	GrantedSeconds  int64      `json:"grantedSeconds"`
	StartAt         time.Time  `json:"startAt"`
	EndAt           *time.Time `json:"endAt,omitempty"`
	Status          int        `json:"status"`
	RevokedAt       *time.Time `json:"revokedAt,omitempty"`
	Remark          string     `json:"remark"`
	CreatedAt       time.Time  `json:"createdAt"`
}

type adminMembershipGrantCreateRequest struct {
	UserID        int    `json:"userId"`
	Version       int    `json:"version"`
	DurationUnit  string `json:"durationUnit"`
	DurationValue int    `json:"durationValue"`
	Remark        string `json:"remark"`
}

type adminMembershipRevokeRequest struct {
	Remark string `json:"remark"`
}

// MembershipServer 处理管理端用户会员状态查询、管理员手动发放版本授权与撤销回收 HTTP 接口。
type MembershipServer struct {
	memberships MembershipService
}

// NewMembershipServer 创建管理端会员管理 HTTP Handler。
func NewMembershipServer(memberships MembershipService) *MembershipServer {
	return &MembershipServer{memberships: memberships}
}

// GetUserMembership 获取指定产品用户的实时会员状态（status=1 永久 / status=0+expireAt 定期）。
func (s *MembershipServer) GetUserMembership(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	item, err := s.memberships.GetUserMembership(ctx.Request.Context(), prod.ID, parsePathID(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toAdminUserMembershipResponse(item), "user membership loaded")
}

// ListGrants 分页查询当前产品下的会员版本授权记录列表（支持按用户、来源、状态、订单号筛选）。
func (s *MembershipServer) ListGrants(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	userID, err := parseOptInt(ctx.Query("userId"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "userId 必须为非负整数")
		return
	}
	sourceType, err := parseOptInt(ctx.Query("sourceType"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "sourceType 必须为非负整数")
		return
	}
	statusPtr, err := parseOptInt(ctx.Query("status"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "status 必须为非负整数")
		return
	}
	currentPage := parsePage(ctx)
	items, total, err := s.memberships.ListGrants(ctx.Request.Context(), prod.ID, model.MembershipGrantListFilter{
		UserID:     userID,
		SourceType: sourceType,
		Status:     statusPtr,
		OrderNo:    strings.TrimSpace(ctx.Query("orderNo")),
	}, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]adminMembershipGrantResponse, 0, len(items))
	for _, item := range items {
		views = append(views, toAdminMembershipGrantResponse(item))
	}
	httpx.Success(ctx, pageResponse[adminMembershipGrantResponse]{
		Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize,
	}, "membership grants loaded")
}

// GrantByAdmin 由管理员手动向用户授予指定版本（1~4）与时长的会员，成功返回 HTTP 201。
func (s *MembershipServer) GrantByAdmin(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	var body adminMembershipGrantCreateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	actor := currentPrincipal(ctx)
	grant, member, err := s.memberships.GrantByAdmin(ctx.Request.Context(), prod.ID, model.MembershipGrantCreateInput{
		UserID:          body.UserID,
		Version:         body.Version,
		DurationUnit:    body.DurationUnit,
		DurationValue:   body.DurationValue,
		OperatorAdminID: actor.AdminID,
		Remark:          body.Remark,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconv.Itoa(grant.ID))
	httpx.Created(ctx, struct {
		Grant      adminMembershipGrantResponse `json:"grant"`
		Membership adminUserMembershipResponse  `json:"membership"`
	}{
		Grant:      toAdminMembershipGrantResponse(grant),
		Membership: toAdminUserMembershipResponse(member),
	}, "membership granted")
}

// RevokeGrant 撤销指定有效会员授权记录并返回重算后的最新会员状态。
func (s *MembershipServer) RevokeGrant(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	var body adminMembershipRevokeRequest
	_ = ctx.ShouldBindJSON(&body)
	targetID := parsePathID(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	actor := currentPrincipal(ctx)
	member, err := s.memberships.RevokeGrant(ctx.Request.Context(), prod.ID, targetID, actor.AdminID, body.Remark)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toAdminUserMembershipResponse(member), "membership grant revoked")
}

// toAdminUserMembershipResponse 将用户会员领域对象转换为管理端响应 DTO。
func toAdminUserMembershipResponse(item model.UserMembership) adminUserMembershipResponse {
	return adminUserMembershipResponse{
		UserID:          item.UserID,
		IsMember:        item.IsMember,
		Status:          item.Status,
		Version:         item.Version,
		Level:           item.Level,
		StartedAt:       item.StartedAt,
		VersionExpireAt: item.VersionExpireAt,
		ExpireAt:        item.ExpireAt,
		UpdatedAt:       item.UpdatedAt,
	}
}

// toAdminMembershipGrantResponse 将会员授权记录领域对象转换为管理端响应 DTO。
func toAdminMembershipGrantResponse(item model.MembershipGrant) adminMembershipGrantResponse {
	return adminMembershipGrantResponse{
		ID:              item.ID,
		UserID:          item.UserID,
		SourceType:      item.SourceType,
		OrderNo:         item.OrderNo,
		PlanID:          item.PlanID,
		OperatorAdminID: item.OperatorAdminID,
		Version:         item.Version,
		IsLifetime:      item.IsLifetime,
		DurationUnit:    item.DurationUnit,
		DurationValue:   item.DurationValue,
		GrantedSeconds:  item.GrantedSeconds,
		StartAt:         item.StartAt,
		EndAt:           item.EndAt,
		Status:          item.Status,
		RevokedAt:       item.RevokedAt,
		Remark:          item.Remark,
		CreatedAt:       item.CreatedAt,
	}
}
