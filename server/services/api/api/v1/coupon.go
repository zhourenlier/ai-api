package v1

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
	"project.com/services/common"
)

// CouponService 定义用户端公开领券、口令兑券与我的优惠券查询的窄业务接口。
type CouponService interface {
	ListPublic(ctx context.Context, target model.ProductTarget) ([]model.ClientCoupon, error)
	Claim(ctx context.Context, target model.ProductTarget, couponID, userID int) (model.ClientUserCoupon, error)
	Redeem(ctx context.Context, target model.ProductTarget, code string, userID int) (model.ClientUserCoupon, error)
	ListMyCoupons(ctx context.Context, target model.ProductTarget, userID int, status *int, page, pageSize int) ([]model.ClientUserCoupon, int, error)
}

type redeemCouponRequest struct {
	Code string `json:"code"`
}

// CouponServer 处理用户端公开领券列表、领券、兑换码领券与我的优惠券接口。
type CouponServer struct {
	coupons CouponService
}

// NewCouponServer 创建用户端优惠券 HTTP Handler。
func NewCouponServer(coupons CouponService) *CouponServer {
	return &CouponServer{coupons: coupons}
}

// ListPublic 返回当前产品下对 C 端公开可领取的优惠券列表（无需登录）。
func (s *CouponServer) ListPublic(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	items, err := s.coupons.ListPublic(ctx.Request.Context(), model.ProductTarget{
		ID: prod.ID, Key: prod.Key, QueueMode: prod.QueueMode,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct {
		Items []model.ClientCoupon `json:"items"`
	}{Items: items}, "coupons loaded")
}

// Claim 由已登录用户领取指定 ID 的公开优惠券，成功返回 HTTP 201。
func (s *CouponServer) Claim(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	couponID, err := strconv.Atoi(strings.TrimSpace(ctx.Param("id")))
	if err != nil || couponID <= 0 {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "优惠券 ID 必须为正整数")
		return
	}
	claimed, err := s.coupons.Claim(ctx.Request.Context(), prod, couponID, principal.UserID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Created(ctx, claimed, "coupon claimed")
}

// Redeem 由已登录用户凭兑换码领取优惠券（支持隐藏券），成功返回 HTTP 201。
func (s *CouponServer) Redeem(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	var body redeemCouponRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	claimed, err := s.coupons.Redeem(ctx.Request.Context(), prod, body.Code, principal.UserID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Created(ctx, claimed, "coupon redeemed")
}

// ListMyCoupons 分页查询当前登录用户的“我的优惠券”列表。
func (s *CouponServer) ListMyCoupons(ctx *gin.Context) {
	prod, principal, ok := requireClientProductAndUser(ctx)
	if !ok {
		return
	}
	var statusPtr *int
	if raw := strings.TrimSpace(ctx.Query("status")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "status 必须为非负整数")
			return
		}
		statusPtr = &v
	}
	page, _ := strconv.Atoi(ctx.Query("page"))
	pageSize, _ := strconv.Atoi(ctx.Query("pageSize"))
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	items, total, err := s.coupons.ListMyCoupons(ctx.Request.Context(), prod, principal.UserID, statusPtr, page, pageSize)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct {
		Items    []model.ClientUserCoupon `json:"items"`
		Total    int                      `json:"total"`
		Page     int                      `json:"page"`
		PageSize int                      `json:"pageSize"`
	}{Items: items, Total: total, Page: page, PageSize: pageSize}, "user coupons loaded")
}

// requireClientProductAndUser 统一提取用户端产品上下文与已鉴权用户主体。
func requireClientProductAndUser(ctx *gin.Context) (model.ProductTarget, common.UserPrincipal, bool) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return model.ProductTarget{}, common.UserPrincipal{}, false
	}
	principal, ok := common.GetUserPrincipal(ctx)
	if !ok || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录后再操作")
		return model.ProductTarget{}, common.UserPrincipal{}, false
	}
	return model.ProductTarget{ID: prod.ID, Key: prod.Key, QueueMode: prod.QueueMode}, principal, true
}
