package commerce

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
)

// CouponService 定义管理端优惠券模板、派发、持券作废与使用记录查询的窄业务接口。
type CouponService interface {
	List(ctx context.Context, productID int, filter model.CouponListFilter, page model.Page) ([]model.Coupon, int, error)
	GetByID(ctx context.Context, productID, couponID int) (model.Coupon, error)
	Create(ctx context.Context, productID int, input model.CouponUpsertInput) (model.Coupon, error)
	Update(ctx context.Context, productID, couponID int, input model.CouponUpsertInput) (model.Coupon, error)
	Delete(ctx context.Context, productID, couponID int) error
	GrantToUser(ctx context.Context, productID, couponID, userID int) (model.UserCoupon, error)
	ListUserCoupons(ctx context.Context, productID int, filter model.UserCouponListFilter, page model.Page) ([]model.UserCoupon, int, error)
	RevokeUserCoupon(ctx context.Context, productID, userCouponID int) error
	ListUsages(ctx context.Context, productID int, filter model.CouponUsageListFilter, page model.Page) ([]model.CouponUsage, int, error)
}

type adminCouponResponse struct {
	ID               int        `json:"id"`
	Code             string     `json:"code"`
	Name             string     `json:"name"`
	IsPublic         bool       `json:"isPublic"`
	ScopeType        int        `json:"scopeType"`
	PlanTypes        []int      `json:"planTypes"`
	PlanIDs          []int      `json:"planIds"`
	DiscountType     int        `json:"discountType"`
	DiscountValue    int64      `json:"discountValue"`
	MinAmountCents   int64      `json:"minAmountCents"`
	ClaimStartAt     *time.Time `json:"claimStartAt,omitempty"`
	ClaimEndAt       *time.Time `json:"claimEndAt,omitempty"`
	ExpireType       int        `json:"expireType"`
	ExpireDays       int        `json:"expireDays"`
	ExpireAt         *time.Time `json:"expireAt,omitempty"`
	TotalCount       int        `json:"totalCount"`
	PerUserLimit     int        `json:"perUserLimit"`
	ClaimedCount     int        `json:"claimedCount"`
	ClaimedUserCount int        `json:"claimedUserCount"`
	UsedCount        int        `json:"usedCount"`
	UsedUserCount    int        `json:"usedUserCount"`
	Status           int        `json:"status"`
	Remark           string     `json:"remark"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

type adminCouponUpsertRequest struct {
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	IsPublic       *bool      `json:"isPublic"`
	ScopeType      int        `json:"scopeType"`
	PlanTypes      []int      `json:"planTypes"`
	PlanIDs        []int      `json:"planIds"`
	DiscountType   int        `json:"discountType"`
	DiscountValue  int64      `json:"discountValue"`
	MinAmountCents int64      `json:"minAmountCents"`
	ClaimStartAt   *time.Time `json:"claimStartAt"`
	ClaimEndAt     *time.Time `json:"claimEndAt"`
	ExpireType     int        `json:"expireType"`
	ExpireDays     int        `json:"expireDays"`
	ExpireAt       *time.Time `json:"expireAt"`
	TotalCount     int        `json:"totalCount"`
	PerUserLimit   *int       `json:"perUserLimit"`
	Status         *int       `json:"status"`
	Remark         string     `json:"remark"`
}

type adminCouponGrantRequest struct {
	UserID int `json:"userId"`
}

type adminUserCouponResponse struct {
	ID         int        `json:"id"`
	CouponID   int        `json:"couponId"`
	CouponCode string     `json:"couponCode"`
	CouponName string     `json:"couponName"`
	UserID     int        `json:"userId"`
	Status     int        `json:"status"`
	OrderNo    string     `json:"orderNo"`
	ExpireAt   time.Time  `json:"expireAt"`
	ClaimedAt  time.Time  `json:"claimedAt"`
	UsedAt     *time.Time `json:"usedAt,omitempty"`
}

type adminCouponUsageResponse struct {
	ID            int        `json:"id"`
	CouponID      int        `json:"couponId"`
	CouponCode    string     `json:"couponCode"`
	CouponName    string     `json:"couponName"`
	UserCouponID  int        `json:"userCouponId"`
	UserID        int        `json:"userId"`
	OrderNo       string     `json:"orderNo"`
	DiscountCents int64      `json:"discountCents"`
	Status        int        `json:"status"`
	UsedAt        time.Time  `json:"usedAt"`
	RefundedAt    *time.Time `json:"refundedAt,omitempty"`
}

// CouponServer 处理管理端优惠券模板管理、定向派发、单张作废与使用记录查询接口。
type CouponServer struct {
	coupons CouponService
}

// NewCouponServer 创建管理端优惠券 HTTP Handler。
func NewCouponServer(coupons CouponService) *CouponServer {
	return &CouponServer{coupons: coupons}
}

// List 分页查询当前产品的优惠券模板列表（含领取人数与已使用人数统计）。
func (s *CouponServer) List(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	statusPtr, err := parseOptInt(ctx.Query("status"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "status 必须为非负整数")
		return
	}
	isPublicPtr, err := parseOptBool(ctx.Query("isPublic"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "isPublic 必须为布尔值")
		return
	}
	currentPage := parsePage(ctx)
	items, total, err := s.coupons.List(ctx.Request.Context(), prod.ID, model.CouponListFilter{
		Keyword:  strings.TrimSpace(ctx.Query("keyword")),
		Status:   statusPtr,
		IsPublic: isPublicPtr,
	}, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]adminCouponResponse, 0, len(items))
	for _, item := range items {
		views = append(views, toAdminCouponResponse(item))
	}
	httpx.Success(ctx, pageResponse[adminCouponResponse]{
		Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize,
	}, "coupons loaded")
}

// Get 获取单条优惠券模板详情。
func (s *CouponServer) Get(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	item, err := s.coupons.GetByID(ctx.Request.Context(), prod.ID, parsePathID(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toAdminCouponResponse(item), "coupon loaded")
}

// Create 新增优惠券模板，成功返回 HTTP 201。
func (s *CouponServer) Create(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	var body adminCouponUpsertRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	created, err := s.coupons.Create(ctx.Request.Context(), prod.ID, toCouponUpsertInput(body))
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconv.Itoa(created.ID))
	httpx.Created(ctx, toAdminCouponResponse(created), "coupon created")
}

// Update 更新指定优惠券模板配置。
func (s *CouponServer) Update(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	var body adminCouponUpsertRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	targetID := parsePathID(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	updated, err := s.coupons.Update(ctx.Request.Context(), prod.ID, targetID, toCouponUpsertInput(body))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toAdminCouponResponse(updated), "coupon updated")
}

// Delete 软删除指定优惠券模板。
func (s *CouponServer) Delete(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	targetID := parsePathID(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	if err := s.coupons.Delete(ctx.Request.Context(), prod.ID, targetID); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "coupon deleted")
}

// Grant 向指定用户定向派发一张优惠券（支持内部全免券发放），成功返回 HTTP 201。
func (s *CouponServer) Grant(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	var body adminCouponGrantRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	targetID := parsePathID(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	granted, err := s.coupons.GrantToUser(ctx.Request.Context(), prod.ID, targetID, body.UserID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Created(ctx, toAdminUserCouponResponse(granted), "coupon granted")
}

// ListUserCoupons 分页查询当前产品下的用户领券明细列表。
func (s *CouponServer) ListUserCoupons(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	userID, err := parseOptInt(ctx.Query("userId"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "userId 必须为非负整数")
		return
	}
	couponID, err := parseOptInt(ctx.Query("couponId"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "couponId 必须为非负整数")
		return
	}
	statusPtr, err := parseOptInt(ctx.Query("status"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "status 必须为非负整数")
		return
	}
	currentPage := parsePage(ctx)
	items, total, err := s.coupons.ListUserCoupons(ctx.Request.Context(), prod.ID, model.UserCouponListFilter{
		UserID: userID, CouponID: couponID, Status: statusPtr,
	}, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]adminUserCouponResponse, 0, len(items))
	for _, item := range items {
		views = append(views, toAdminUserCouponResponse(item))
	}
	httpx.Success(ctx, pageResponse[adminUserCouponResponse]{
		Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize,
	}, "user coupons loaded")
}

// RevokeUserCoupon 紧急作废单张未使用的用户优惠券。
func (s *CouponServer) RevokeUserCoupon(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	targetID := parsePathID(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	if err := s.coupons.RevokeUserCoupon(ctx.Request.Context(), prod.ID, targetID); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, "user coupon revoked")
}

// ListUsages 分页查询当前产品下的优惠券核销与原路退回使用记录。
func (s *CouponServer) ListUsages(ctx *gin.Context) {
	prod, ok := requireProduct(ctx)
	if !ok {
		return
	}
	couponID, err := parseOptInt(ctx.Query("couponId"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "couponId 必须为非负整数")
		return
	}
	userID, err := parseOptInt(ctx.Query("userId"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "userId 必须为非负整数")
		return
	}
	statusPtr, err := parseOptInt(ctx.Query("status"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "status 必须为非负整数")
		return
	}
	currentPage := parsePage(ctx)
	items, total, err := s.coupons.ListUsages(ctx.Request.Context(), prod.ID, model.CouponUsageListFilter{
		CouponID: couponID, UserID: userID, OrderNo: strings.TrimSpace(ctx.Query("orderNo")), Status: statusPtr,
	}, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]adminCouponUsageResponse, 0, len(items))
	for _, item := range items {
		views = append(views, adminCouponUsageResponse{
			ID:            item.ID,
			CouponID:      item.CouponID,
			CouponCode:    item.CouponCode,
			CouponName:    item.CouponName,
			UserCouponID:  item.UserCouponID,
			UserID:        item.UserID,
			OrderNo:       item.OrderNo,
			DiscountCents: item.DiscountCents,
			Status:        item.Status,
			UsedAt:        item.UsedAt,
			RefundedAt:    item.RefundedAt,
		})
	}
	httpx.Success(ctx, pageResponse[adminCouponUsageResponse]{
		Items: views, Total: total, Page: currentPage.Page, PageSize: currentPage.PageSize,
	}, "coupon usages loaded")
}

// toCouponUpsertInput 将管理端优惠券请求体转换为领域入参并补齐安全默认值。
func toCouponUpsertInput(body adminCouponUpsertRequest) model.CouponUpsertInput {
	isPublic := true
	if body.IsPublic != nil {
		isPublic = *body.IsPublic
	}
	perUserLimit := 1
	if body.PerUserLimit != nil {
		perUserLimit = *body.PerUserLimit
	}
	status := sharedmodel.CouponStatusEnabled
	if body.Status != nil {
		status = *body.Status
	}
	return model.CouponUpsertInput{
		Code:           body.Code,
		Name:           body.Name,
		IsPublic:       isPublic,
		ScopeType:      body.ScopeType,
		PlanTypes:      body.PlanTypes,
		PlanIDs:        body.PlanIDs,
		DiscountType:   body.DiscountType,
		DiscountValue:  body.DiscountValue,
		MinAmountCents: body.MinAmountCents,
		ClaimStartAt:   body.ClaimStartAt,
		ClaimEndAt:     body.ClaimEndAt,
		ExpireType:     body.ExpireType,
		ExpireDays:     body.ExpireDays,
		ExpireAt:       body.ExpireAt,
		TotalCount:     body.TotalCount,
		PerUserLimit:   perUserLimit,
		Status:         status,
		Remark:         body.Remark,
	}
}

// toAdminCouponResponse 将领域优惠券对象转换为管理端响应 DTO。
func toAdminCouponResponse(item model.Coupon) adminCouponResponse {
	return adminCouponResponse{
		ID:               item.ID,
		Code:             item.Code,
		Name:             item.Name,
		IsPublic:         item.IsPublic,
		ScopeType:        item.ScopeType,
		PlanTypes:        item.PlanTypes,
		PlanIDs:          item.PlanIDs,
		DiscountType:     item.DiscountType,
		DiscountValue:    item.DiscountValue,
		MinAmountCents:   item.MinAmountCents,
		ClaimStartAt:     item.ClaimStartAt,
		ClaimEndAt:       item.ClaimEndAt,
		ExpireType:       item.ExpireType,
		ExpireDays:       item.ExpireDays,
		ExpireAt:         item.ExpireAt,
		TotalCount:       item.TotalCount,
		PerUserLimit:     item.PerUserLimit,
		ClaimedCount:     item.ClaimedCount,
		ClaimedUserCount: item.ClaimedUserCount,
		UsedCount:        item.UsedCount,
		UsedUserCount:    item.UsedUserCount,
		Status:           item.Status,
		Remark:           item.Remark,
		CreatedAt:        item.CreatedAt,
		UpdatedAt:        item.UpdatedAt,
	}
}

// toAdminUserCouponResponse 将用户持券领域对象转换为管理端响应 DTO。
func toAdminUserCouponResponse(item model.UserCoupon) adminUserCouponResponse {
	return adminUserCouponResponse{
		ID:         item.ID,
		CouponID:   item.CouponID,
		CouponCode: item.CouponCode,
		CouponName: item.CouponName,
		UserID:     item.UserID,
		Status:     item.Status,
		OrderNo:    item.OrderNo,
		ExpireAt:   item.ExpireAt,
		ClaimedAt:  item.ClaimedAt,
		UsedAt:     item.UsedAt,
	}
}
