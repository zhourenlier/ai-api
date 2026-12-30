package v1

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	"project.com/services/admin/api/v1/httpkit"
	"project.com/services/admin/model"
)

type adminPlanPaymentConfigDTO struct {
	WechatMchID      string `json:"wechatMchId,omitempty"`
	AlipayMchID      string `json:"alipayMchId,omitempty"`
	IOSProductID     string `json:"iosProductId,omitempty"`
	AndroidProductID string `json:"androidProductId,omitempty"`
	AutoRenew        bool   `json:"autoRenew,omitempty"`
}

type membershipPlanInfoDTO struct {
	Version       int                     `json:"version"`
	Level         int                     `json:"level"`
	DurationUnit  string                  `json:"durationUnit"`
	DurationValue int                     `json:"durationValue"`
	BonusPoints   sharedmodel.PointAmount `json:"bonusPoints"`
}

type pointsPlanInfoDTO struct {
	Points          sharedmodel.PointAmount `json:"points"`
	BonusPoints     sharedmodel.PointAmount `json:"bonusPoints"`
	ExpireDays      int                     `json:"expireDays"`
	BonusExpireDays *int                    `json:"bonusExpireDays,omitempty"`
}

type adminMembershipPlanResponse struct {
	ID                 int                       `json:"id"`
	PlanType           int                       `json:"planType"`
	Code               string                    `json:"code"`
	Name               string                    `json:"name"`
	Subtitle           string                    `json:"subtitle"`
	Badge              string                    `json:"badge"`
	Currency           string                    `json:"currency"`
	PriceCents         int64                     `json:"priceCents"`
	OriginalPriceCents int64                     `json:"originalPriceCents"`
	AllowCustomPrice   bool                      `json:"allowCustomPrice"`
	Status             int                       `json:"status"`
	SortOrder          int                       `json:"sortOrder"`
	PaymentConfig      adminPlanPaymentConfigDTO `json:"paymentConfig"`
	PlanInfo           membershipPlanInfoDTO     `json:"planInfo"`
	Params             map[string]any            `json:"params"`
	Remark             string                    `json:"remark"`
	CreatedAt          time.Time                 `json:"createdAt"`
	UpdatedAt          time.Time                 `json:"updatedAt"`
}

type adminPointsPlanResponse struct {
	ID                 int                       `json:"id"`
	PlanType           int                       `json:"planType"`
	Code               string                    `json:"code"`
	Name               string                    `json:"name"`
	Subtitle           string                    `json:"subtitle"`
	Badge              string                    `json:"badge"`
	Currency           string                    `json:"currency"`
	PriceCents         int64                     `json:"priceCents"`
	OriginalPriceCents int64                     `json:"originalPriceCents"`
	AllowCustomPrice   bool                      `json:"allowCustomPrice"`
	Status             int                       `json:"status"`
	SortOrder          int                       `json:"sortOrder"`
	PaymentConfig      adminPlanPaymentConfigDTO `json:"paymentConfig"`
	PlanInfo           pointsPlanInfoDTO         `json:"planInfo"`
	Params             map[string]any            `json:"params"`
	Remark             string                    `json:"remark"`
	CreatedAt          time.Time                 `json:"createdAt"`
	UpdatedAt          time.Time                 `json:"updatedAt"`
}

type adminMembershipPlanCreateRequest struct {
	Code               string                    `json:"code"`
	Name               string                    `json:"name"`
	Subtitle           string                    `json:"subtitle"`
	Badge              string                    `json:"badge"`
	Currency           string                    `json:"currency"`
	PriceCents         int64                     `json:"priceCents"`
	OriginalPriceCents int64                     `json:"originalPriceCents"`
	AllowCustomPrice   bool                      `json:"allowCustomPrice"`
	Status             *int                      `json:"status"`
	SortOrder          *int                      `json:"sortOrder"`
	PaymentConfig      adminPlanPaymentConfigDTO `json:"paymentConfig"`
	PlanInfo           *membershipPlanInfoDTO    `json:"planInfo"`
	Params             map[string]any            `json:"params"`
	Remark             string                    `json:"remark"`
}

type adminMembershipPlanUpdateRequest struct {
	Code               *string                    `json:"code"`
	Name               *string                    `json:"name"`
	Subtitle           *string                    `json:"subtitle"`
	Badge              *string                    `json:"badge"`
	Currency           *string                    `json:"currency"`
	PriceCents         *int64                     `json:"priceCents"`
	OriginalPriceCents *int64                     `json:"originalPriceCents"`
	AllowCustomPrice   *bool                      `json:"allowCustomPrice"`
	Status             *int                       `json:"status"`
	SortOrder          *int                       `json:"sortOrder"`
	PaymentConfig      *adminPlanPaymentConfigDTO `json:"paymentConfig"`
	PlanInfo           *membershipPlanInfoDTO     `json:"planInfo"`
	Params             map[string]any             `json:"params"`
	Remark             *string                    `json:"remark"`
}

type adminPointsPlanCreateRequest struct {
	Code               string                    `json:"code"`
	Name               string                    `json:"name"`
	Subtitle           string                    `json:"subtitle"`
	Badge              string                    `json:"badge"`
	Currency           string                    `json:"currency"`
	PriceCents         int64                     `json:"priceCents"`
	OriginalPriceCents int64                     `json:"originalPriceCents"`
	AllowCustomPrice   bool                      `json:"allowCustomPrice"`
	Status             *int                      `json:"status"`
	SortOrder          *int                      `json:"sortOrder"`
	PaymentConfig      adminPlanPaymentConfigDTO `json:"paymentConfig"`
	PlanInfo           *pointsPlanInfoDTO        `json:"planInfo"`
	Params             map[string]any            `json:"params"`
	Remark             string                    `json:"remark"`
}

type adminPointsPlanUpdateRequest struct {
	Code               *string                    `json:"code"`
	Name               *string                    `json:"name"`
	Subtitle           *string                    `json:"subtitle"`
	Badge              *string                    `json:"badge"`
	Currency           *string                    `json:"currency"`
	PriceCents         *int64                     `json:"priceCents"`
	OriginalPriceCents *int64                     `json:"originalPriceCents"`
	AllowCustomPrice   *bool                      `json:"allowCustomPrice"`
	Status             *int                       `json:"status"`
	SortOrder          *int                       `json:"sortOrder"`
	PaymentConfig      *adminPlanPaymentConfigDTO `json:"paymentConfig"`
	PlanInfo           *pointsPlanInfoDTO         `json:"planInfo"`
	Params             map[string]any             `json:"params"`
	Remark             *string                    `json:"remark"`
}

// PlanServer 处理管理端会员套餐与积分套餐的独立分类型 CRUD 与软删除接口。
type PlanServer struct {
	plans PlanService
}

// NewPlanServer 创建管理端套餐 HTTP Handler。
func NewPlanServer(plans PlanService) *PlanServer {
	return &PlanServer{plans: plans}
}

// ListMembership 分页查询当前所选产品的未软删除会员套餐列表。
func (s *PlanServer) ListMembership(ctx *gin.Context) {
	prod, filter, currentPage, ok := parsePlanListParams(ctx)
	if !ok {
		return
	}
	items, total, err := s.plans.ListByType(ctx.Request.Context(), prod.ID, sharedmodel.PlanTypeMembership, filter, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]adminMembershipPlanResponse, 0, len(items))
	for _, item := range items {
		views = append(views, toAdminMembershipPlanResponse(item))
	}
	httpx.Success(ctx, pageResponse[adminMembershipPlanResponse]{
		Items:    views,
		Total:    total,
		Page:     currentPage.Page,
		PageSize: currentPage.PageSize,
	}, "membership plans loaded")
}

// GetMembership 获取当前所选产品中的单条未软删除会员套餐详情。
func (s *PlanServer) GetMembership(ctx *gin.Context) {
	prod, ok := requireProductContext(ctx)
	if !ok {
		return
	}
	item, err := s.plans.GetByIDAndType(ctx.Request.Context(), prod.ID, id(ctx), sharedmodel.PlanTypeMembership)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toAdminMembershipPlanResponse(item), "membership plan loaded")
}

// CreateMembership 在当前所选产品中新增会员套餐，成功返回 HTTP 201。
func (s *PlanServer) CreateMembership(ctx *gin.Context) {
	prod, ok := requireProductContext(ctx)
	if !ok {
		return
	}
	var body adminMembershipPlanCreateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePlanBindError(ctx, err)
		return
	}
	created, err := s.plans.Create(ctx.Request.Context(), prod.ID, model.PlanCreateInput{
		PlanType:           sharedmodel.PlanTypeMembership,
		Code:               body.Code,
		Name:               body.Name,
		Subtitle:           body.Subtitle,
		Badge:              body.Badge,
		Currency:           body.Currency,
		PriceCents:         body.PriceCents,
		OriginalPriceCents: body.OriginalPriceCents,
		AllowCustomPrice:   body.AllowCustomPrice,
		Status:             body.Status,
		SortOrder:          body.SortOrder,
		PaymentConfig:      toSharedPaymentConfig(body.PaymentConfig),
		MembershipInfo:     toSharedMembershipInfo(body.PlanInfo),
		Params:             body.Params,
		Remark:             body.Remark,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconv.Itoa(created.ID))
	httpx.Created(ctx, toAdminMembershipPlanResponse(created), "membership plan created")
}

// UpdateMembership 修改当前所选产品中的会员套餐（支持启用/禁用切换）。
func (s *PlanServer) UpdateMembership(ctx *gin.Context) {
	prod, ok := requireProductContext(ctx)
	if !ok {
		return
	}
	var body adminMembershipPlanUpdateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePlanBindError(ctx, err)
		return
	}
	targetID := id(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	updated, err := s.plans.Update(ctx.Request.Context(), prod.ID, targetID, sharedmodel.PlanTypeMembership, model.PlanUpdateInput{
		Code:               body.Code,
		Name:               body.Name,
		Subtitle:           body.Subtitle,
		Badge:              body.Badge,
		Currency:           body.Currency,
		PriceCents:         body.PriceCents,
		OriginalPriceCents: body.OriginalPriceCents,
		AllowCustomPrice:   body.AllowCustomPrice,
		Status:             body.Status,
		SortOrder:          body.SortOrder,
		PaymentConfig:      toSharedPaymentConfigPtr(body.PaymentConfig),
		MembershipInfo:     toSharedMembershipInfo(body.PlanInfo),
		Params:             body.Params,
		HasParams:          body.Params != nil,
		Remark:             body.Remark,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toAdminMembershipPlanResponse(updated), "membership plan updated")
}

// DeleteMembership 软删除当前所选产品中的会员套餐。
func (s *PlanServer) DeleteMembership(ctx *gin.Context) {
	s.softDeleteByType(ctx, sharedmodel.PlanTypeMembership, "membership plan deleted")
}

// ListPoints 分页查询当前所选产品的未软删除积分套餐列表。
func (s *PlanServer) ListPoints(ctx *gin.Context) {
	prod, filter, currentPage, ok := parsePlanListParams(ctx)
	if !ok {
		return
	}
	items, total, err := s.plans.ListByType(ctx.Request.Context(), prod.ID, sharedmodel.PlanTypePoints, filter, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]adminPointsPlanResponse, 0, len(items))
	for _, item := range items {
		views = append(views, toAdminPointsPlanResponse(item))
	}
	httpx.Success(ctx, pageResponse[adminPointsPlanResponse]{
		Items:    views,
		Total:    total,
		Page:     currentPage.Page,
		PageSize: currentPage.PageSize,
	}, "points plans loaded")
}

// GetPoints 获取当前所选产品中的单条未软删除积分套餐详情。
func (s *PlanServer) GetPoints(ctx *gin.Context) {
	prod, ok := requireProductContext(ctx)
	if !ok {
		return
	}
	item, err := s.plans.GetByIDAndType(ctx.Request.Context(), prod.ID, id(ctx), sharedmodel.PlanTypePoints)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toAdminPointsPlanResponse(item), "points plan loaded")
}

// CreatePoints 在当前所选产品中新增积分套餐，成功返回 HTTP 201。
func (s *PlanServer) CreatePoints(ctx *gin.Context) {
	prod, ok := requireProductContext(ctx)
	if !ok {
		return
	}
	var body adminPointsPlanCreateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePlanBindError(ctx, err)
		return
	}
	created, err := s.plans.Create(ctx.Request.Context(), prod.ID, model.PlanCreateInput{
		PlanType:           sharedmodel.PlanTypePoints,
		Code:               body.Code,
		Name:               body.Name,
		Subtitle:           body.Subtitle,
		Badge:              body.Badge,
		Currency:           body.Currency,
		PriceCents:         body.PriceCents,
		OriginalPriceCents: body.OriginalPriceCents,
		AllowCustomPrice:   body.AllowCustomPrice,
		Status:             body.Status,
		SortOrder:          body.SortOrder,
		PaymentConfig:      toSharedPaymentConfig(body.PaymentConfig),
		PointsInfo:         toSharedPointsInfo(body.PlanInfo),
		Params:             body.Params,
		Remark:             body.Remark,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconv.Itoa(created.ID))
	httpx.Created(ctx, toAdminPointsPlanResponse(created), "points plan created")
}

// UpdatePoints 修改当前所选产品中的积分套餐（支持启用/禁用切换）。
func (s *PlanServer) UpdatePoints(ctx *gin.Context) {
	prod, ok := requireProductContext(ctx)
	if !ok {
		return
	}
	var body adminPointsPlanUpdateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		writePlanBindError(ctx, err)
		return
	}
	targetID := id(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	updated, err := s.plans.Update(ctx.Request.Context(), prod.ID, targetID, sharedmodel.PlanTypePoints, model.PlanUpdateInput{
		Code:               body.Code,
		Name:               body.Name,
		Subtitle:           body.Subtitle,
		Badge:              body.Badge,
		Currency:           body.Currency,
		PriceCents:         body.PriceCents,
		OriginalPriceCents: body.OriginalPriceCents,
		AllowCustomPrice:   body.AllowCustomPrice,
		Status:             body.Status,
		SortOrder:          body.SortOrder,
		PaymentConfig:      toSharedPaymentConfigPtr(body.PaymentConfig),
		PointsInfo:         toSharedPointsInfo(body.PlanInfo),
		Params:             body.Params,
		HasParams:          body.Params != nil,
		Remark:             body.Remark,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toAdminPointsPlanResponse(updated), "points plan updated")
}

// DeletePoints 软删除当前所选产品中的积分套餐。
func (s *PlanServer) DeletePoints(ctx *gin.Context) {
	s.softDeleteByType(ctx, sharedmodel.PlanTypePoints, "points plan deleted")
}

// softDeleteByType 公共软删除处理，记录审计目标 ID 并在目标不属于当前类型时返回 404。
func (s *PlanServer) softDeleteByType(ctx *gin.Context, planType int, msg string) {
	prod, ok := requireProductContext(ctx)
	if !ok {
		return
	}
	targetID := id(ctx)
	ctx.Set(auditTargetIDKey, strconv.Itoa(targetID))
	if err := s.plans.Delete(ctx.Request.Context(), prod.ID, targetID, planType); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, struct{}{}, msg)
}

// writePlanBindError 将套餐积分字段超 2 位小数精度报错与通用 JSON 解析错误区分映射。
func writePlanBindError(ctx *gin.Context, err error) {
	httpkit.WritePointBindError(ctx, err)
}

// requireProductContext 提取请求头 X-Product-Key 解析后的产品上下文，缺失时返回 400。
func requireProductContext(ctx *gin.Context) (httpmw.ProductContext, bool) {
	return httpmw.RequireProductContext(ctx)
}

// parsePlanListParams 解析套餐分页列表的公共查询参数（含状态与支付扩展字段过滤）。
func parsePlanListParams(ctx *gin.Context) (httpmw.ProductContext, model.PlanListFilter, model.Page, bool) {
	prod, ok := requireProductContext(ctx)
	if !ok {
		return httpmw.ProductContext{}, model.PlanListFilter{}, model.Page{}, false
	}
	statusPtr, err := parseOptionalNonNegativeInt(ctx.Query("status"))
	if err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "status 必须为非负整数")
		return httpmw.ProductContext{}, model.PlanListFilter{}, model.Page{}, false
	}
	filter := model.PlanListFilter{
		Keyword:      strings.TrimSpace(ctx.Query("keyword")),
		Status:       statusPtr,
		WechatMchID:  strings.TrimSpace(ctx.Query("wechatMchId")),
		AlipayMchID:  strings.TrimSpace(ctx.Query("alipayMchId")),
		IOSProductID: strings.TrimSpace(ctx.Query("iosProductId")),
	}
	return prod, filter, page(ctx), true
}

// toSharedPaymentConfig 将 HTTP 支付扩展 DTO 转换为共享领域结构体。
func toSharedPaymentConfig(dto adminPlanPaymentConfigDTO) sharedmodel.PlanPaymentConfig {
	return sharedmodel.PlanPaymentConfig{
		WechatMchID:      dto.WechatMchID,
		AlipayMchID:      dto.AlipayMchID,
		IOSProductID:     dto.IOSProductID,
		AndroidProductID: dto.AndroidProductID,
		AutoRenew:        dto.AutoRenew,
	}
}

// toSharedPaymentConfigPtr 将可选 HTTP 支付扩展 DTO 指针转换为共享结构体指针。
func toSharedPaymentConfigPtr(dto *adminPlanPaymentConfigDTO) *sharedmodel.PlanPaymentConfig {
	if dto == nil {
		return nil
	}
	cfg := toSharedPaymentConfig(*dto)
	return &cfg
}

// toSharedMembershipInfo 将会员套餐权益 DTO 指针转换为共享结构体指针。
func toSharedMembershipInfo(dto *membershipPlanInfoDTO) *sharedmodel.MembershipPlanInfo {
	if dto == nil {
		return nil
	}
	return &sharedmodel.MembershipPlanInfo{
		Version:       dto.Version,
		Level:         dto.Level,
		DurationUnit:  dto.DurationUnit,
		DurationValue: dto.DurationValue,
		BonusPoints:   dto.BonusPoints,
	}
}

// toSharedPointsInfo 将积分套餐权益 DTO 指针转换为共享结构体指针。
func toSharedPointsInfo(dto *pointsPlanInfoDTO) *sharedmodel.PointsPlanInfo {
	if dto == nil {
		return nil
	}
	return &sharedmodel.PointsPlanInfo{
		Points:          dto.Points,
		BonusPoints:     dto.BonusPoints,
		ExpireDays:      dto.ExpireDays,
		BonusExpireDays: dto.BonusExpireDays,
	}
}

// toAdminMembershipPlanResponse 将领域会员套餐对象转换为管理端 HTTP 响应 DTO。
func toAdminMembershipPlanResponse(item model.Plan) adminMembershipPlanResponse {
	info := membershipPlanInfoDTO{Version: sharedmodel.PlanDefaultMembershipVersion, Level: sharedmodel.PlanDefaultMembershipLevel}
	if item.MembershipInfo != nil {
		info = membershipPlanInfoDTO{
			Version:       item.MembershipInfo.Version,
			Level:         item.MembershipInfo.Level,
			DurationUnit:  item.MembershipInfo.DurationUnit,
			DurationValue: item.MembershipInfo.DurationValue,
			BonusPoints:   item.MembershipInfo.BonusPoints,
		}
	}
	params := item.Params
	if params == nil {
		params = map[string]any{}
	}
	return adminMembershipPlanResponse{
		ID:                 item.ID,
		PlanType:           item.PlanType,
		Code:               item.Code,
		Name:               item.Name,
		Subtitle:           item.Subtitle,
		Badge:              item.Badge,
		Currency:           item.Currency,
		PriceCents:         item.PriceCents,
		OriginalPriceCents: item.OriginalPriceCents,
		AllowCustomPrice:   item.AllowCustomPrice,
		Status:             item.Status,
		SortOrder:          item.SortOrder,
		PaymentConfig: adminPlanPaymentConfigDTO{
			WechatMchID:      item.PaymentConfig.WechatMchID,
			AlipayMchID:      item.PaymentConfig.AlipayMchID,
			IOSProductID:     item.PaymentConfig.IOSProductID,
			AndroidProductID: item.PaymentConfig.AndroidProductID,
			AutoRenew:        item.PaymentConfig.AutoRenew,
		},
		PlanInfo:  info,
		Params:    params,
		Remark:    item.Remark,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
	}
}

// toAdminPointsPlanResponse 将领域积分套餐对象转换为管理端 HTTP 响应 DTO。
func toAdminPointsPlanResponse(item model.Plan) adminPointsPlanResponse {
	info := pointsPlanInfoDTO{}
	if item.PointsInfo != nil {
		info = pointsPlanInfoDTO{
			Points:          item.PointsInfo.Points,
			BonusPoints:     item.PointsInfo.BonusPoints,
			ExpireDays:      item.PointsInfo.ExpireDays,
			BonusExpireDays: item.PointsInfo.BonusExpireDays,
		}
	}
	params := item.Params
	if params == nil {
		params = map[string]any{}
	}
	return adminPointsPlanResponse{
		ID:                 item.ID,
		PlanType:           item.PlanType,
		Code:               item.Code,
		Name:               item.Name,
		Subtitle:           item.Subtitle,
		Badge:              item.Badge,
		Currency:           item.Currency,
		PriceCents:         item.PriceCents,
		OriginalPriceCents: item.OriginalPriceCents,
		AllowCustomPrice:   item.AllowCustomPrice,
		Status:             item.Status,
		SortOrder:          item.SortOrder,
		PaymentConfig: adminPlanPaymentConfigDTO{
			WechatMchID:      item.PaymentConfig.WechatMchID,
			AlipayMchID:      item.PaymentConfig.AlipayMchID,
			IOSProductID:     item.PaymentConfig.IOSProductID,
			AndroidProductID: item.PaymentConfig.AndroidProductID,
			AutoRenew:        item.PaymentConfig.AutoRenew,
		},
		PlanInfo:  info,
		Params:    params,
		Remark:    item.Remark,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
	}
}
