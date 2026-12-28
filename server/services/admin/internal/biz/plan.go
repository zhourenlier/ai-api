package biz

import (
	"context"
	"log/slog"
	"strings"
	"time"

	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/admin/internal/repository"
	"project.com/services/admin/model"
)

// PlanUsecase 承载管理端会员套餐与积分套餐的强类型校验、软删除及写后精准缓存失效逻辑。
type PlanUsecase struct {
	plans  repository.PlanRepository
	cache  *redisx.Cache
	logger *slog.Logger
}

// NewPlanUsecase 创建管理端套餐管理业务用例。
func NewPlanUsecase(plans repository.PlanRepository, cache *redisx.Cache, logger *slog.Logger) *PlanUsecase {
	return &PlanUsecase{plans: plans, cache: cache, logger: logger}
}

// ListByType 按套餐类型与筛选条件分页查询指定产品的未软删套餐列表。
func (u *PlanUsecase) ListByType(ctx context.Context, productID, planType int, filter model.PlanListFilter, page model.Page) ([]model.Plan, int, error) {
	if !sharedmodel.IsValidPlanType(planType) {
		return nil, 0, model.NewError(model.ErrorInvalid, "INVALID_PLAN_TYPE", "不支持的套餐类型")
	}
	if filter.Status != nil && !sharedmodel.IsValidPlanStatus(*filter.Status) {
		return nil, 0, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "套餐状态仅允许 0(禁用) 或 1(启用)")
	}
	return u.plans.ListByType(ctx, productID, planType, filter, page.Normalize())
}

// GetByIDAndType 按主键与套餐类型查询单条未软删套餐详情，跨类型操作返回 404。
func (u *PlanUsecase) GetByIDAndType(ctx context.Context, productID, planID, planType int) (model.Plan, error) {
	if !sharedmodel.IsValidPlanType(planType) {
		return model.Plan{}, model.NewError(model.ErrorInvalid, "INVALID_PLAN_TYPE", "不支持的套餐类型")
	}
	if planID <= 0 {
		return model.Plan{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "套餐 ID 必须为正整数")
	}
	return u.plans.GetByIDAndType(ctx, productID, planID, planType)
}

// Create 按套餐类型执行强校验并创建新套餐，成功后立即失效对应产品的列表缓存。
func (u *PlanUsecase) Create(ctx context.Context, productID int, input model.PlanCreateInput) (model.Plan, error) {
	prepared, err := buildPlanCreateInput(input)
	if err != nil {
		return model.Plan{}, err
	}
	created, err := u.plans.Create(ctx, productID, prepared)
	if err != nil {
		return model.Plan{}, err
	}
	u.invalidatePlanCache(ctx, productID, created.PlanType, created.ID)
	return created, nil
}

// Update 按套餐类型合并局部修改、执行完整业务校验并落库，成功后失效列表与单条详情缓存。
func (u *PlanUsecase) Update(ctx context.Context, productID, planID, planType int, input model.PlanUpdateInput) (model.Plan, error) {
	if !sharedmodel.IsValidPlanType(planType) {
		return model.Plan{}, model.NewError(model.ErrorInvalid, "INVALID_PLAN_TYPE", "不支持的套餐类型")
	}
	if planID <= 0 {
		return model.Plan{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "套餐 ID 必须为正整数")
	}
	current, err := u.plans.GetByIDAndType(ctx, productID, planID, planType)
	if err != nil {
		return model.Plan{}, err
	}
	prepared, err := mergePlanUpdateInput(current, input)
	if err != nil {
		return model.Plan{}, err
	}
	updated, err := u.plans.Update(ctx, productID, planID, planType, prepared)
	if err != nil {
		return model.Plan{}, err
	}
	u.invalidatePlanCache(ctx, productID, planType, planID)
	return updated, nil
}

// Delete 按主键与套餐类型执行软删除（写入 deleted_at），并主动失效列表与详情缓存。
func (u *PlanUsecase) Delete(ctx context.Context, productID, planID, planType int) error {
	if !sharedmodel.IsValidPlanType(planType) {
		return model.NewError(model.ErrorInvalid, "INVALID_PLAN_TYPE", "不支持的套餐类型")
	}
	if planID <= 0 {
		return model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "套餐 ID 必须为正整数")
	}
	affected, err := u.plans.SoftDelete(ctx, productID, planID, planType, time.Now().UTC())
	if err != nil {
		return err
	}
	if affected == 0 {
		return model.NewError(model.ErrorNotFound, "PLAN_NOT_FOUND", "套餐不存在或已删除")
	}
	u.invalidatePlanCache(ctx, productID, planType, planID)
	return nil
}

// invalidatePlanCache 在后台新增、修改或软删除套餐后使用独立短超时上下文主动删除 Redis 缓存，防止请求取消导致旧缓存残留。
func (u *PlanUsecase) invalidatePlanCache(ctx context.Context, productID, planType, planID int) {
	if u.cache == nil {
		return
	}
	keys := []string{rediskeys.ProductPlanList(productID, planType)}
	if planID > 0 {
		keys = append(keys, rediskeys.ProductPlanDetail(productID, planID))
	}
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := u.cache.Delete(cacheCtx, keys...); err != nil && u.logger != nil {
		u.logger.Warn("invalidate plan cache failed", "product_id", productID, "plan_type", planType, "plan_id", planID, "error", err)
	}
}

// buildPlanCreateInput 校验并归一化新增套餐的公共字段、支付扩展、类型专属权益与 params。
func buildPlanCreateInput(input model.PlanCreateInput) (model.PlanPersistCreateInput, error) {
	if !sharedmodel.IsValidPlanType(input.PlanType) {
		return model.PlanPersistCreateInput{}, model.NewError(model.ErrorInvalid, "INVALID_PLAN_TYPE", "不支持的套餐类型")
	}
	code := strings.TrimSpace(input.Code)
	if !sharedmodel.IsValidPlanCode(code) {
		return model.PlanPersistCreateInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "套餐编码需为 2~64 位字母、数字、下划线或短横线")
	}
	name, subtitle, badge, currency, remark, err := validatePlanTextFields(input.Name, input.Subtitle, input.Badge, input.Currency, input.Remark)
	if err != nil {
		return model.PlanPersistCreateInput{}, err
	}
	if err := sharedmodel.ValidatePlanPricing(input.PriceCents, input.OriginalPriceCents); err != nil {
		return model.PlanPersistCreateInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "价格必须为非负整数分，且划线价非 0 时不得低于售价")
	}
	status := sharedmodel.PlanStatusEnabled
	if input.Status != nil {
		status = *input.Status
	}
	if !sharedmodel.IsValidPlanStatus(status) {
		return model.PlanPersistCreateInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "套餐状态仅允许 0(禁用) 或 1(启用)")
	}
	sortOrder := sharedmodel.PlanDefaultSortOrder
	if input.SortOrder != nil {
		sortOrder = *input.SortOrder
	}
	payCfg, err := sharedmodel.NormalizePlanPaymentConfig(input.PaymentConfig)
	if err != nil {
		return model.PlanPersistCreateInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", err.Error())
	}
	planInfo, err := encodeValidatedPlanInfo(input.PlanType, input.MembershipInfo, input.PointsInfo)
	if err != nil {
		return model.PlanPersistCreateInput{}, err
	}
	params, err := sharedmodel.NormalizePlanParams(input.Params)
	if err != nil {
		return model.PlanPersistCreateInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", err.Error())
	}
	return model.PlanPersistCreateInput{
		PlanType:           input.PlanType,
		Code:               code,
		Name:               name,
		Subtitle:           subtitle,
		Badge:              badge,
		Currency:           currency,
		PriceCents:         input.PriceCents,
		OriginalPriceCents: input.OriginalPriceCents,
		AllowCustomPrice:   input.AllowCustomPrice,
		Status:             status,
		SortOrder:          sortOrder,
		PaymentConfig:      payCfg,
		PlanInfo:           planInfo,
		Params:             params,
		Remark:             remark,
	}, nil
}

// mergePlanUpdateInput 将局部更新入参与现有记录合并并执行全量一致性校验。
func mergePlanUpdateInput(current model.Plan, input model.PlanUpdateInput) (model.PlanPersistUpdateInput, error) {
	code := current.Code
	if input.Code != nil {
		code = strings.TrimSpace(*input.Code)
	}
	if !sharedmodel.IsValidPlanCode(code) {
		return model.PlanPersistUpdateInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "套餐编码需为 2~64 位字母、数字、下划线或短横线")
	}
	rawName := pickString(input.Name, current.Name)
	rawSubtitle := pickString(input.Subtitle, current.Subtitle)
	rawBadge := pickString(input.Badge, current.Badge)
	rawCurrency := pickString(input.Currency, current.Currency)
	rawRemark := pickString(input.Remark, current.Remark)
	name, subtitle, badge, currency, remark, err := validatePlanTextFields(rawName, rawSubtitle, rawBadge, rawCurrency, rawRemark)
	if err != nil {
		return model.PlanPersistUpdateInput{}, err
	}
	priceCents := pickInt64(input.PriceCents, current.PriceCents)
	origPriceCents := pickInt64(input.OriginalPriceCents, current.OriginalPriceCents)
	if err := sharedmodel.ValidatePlanPricing(priceCents, origPriceCents); err != nil {
		return model.PlanPersistUpdateInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "价格必须为非负整数分，且划线价非 0 时不得低于售价")
	}
	allowCustomPrice := current.AllowCustomPrice
	if input.AllowCustomPrice != nil {
		allowCustomPrice = *input.AllowCustomPrice
	}
	status := pickInt(input.Status, current.Status)
	if !sharedmodel.IsValidPlanStatus(status) {
		return model.PlanPersistUpdateInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "套餐状态仅允许 0(禁用) 或 1(启用)")
	}
	sortOrder := pickInt(input.SortOrder, current.SortOrder)
	payCfg := current.PaymentConfig
	if input.PaymentConfig != nil {
		payCfg = *input.PaymentConfig
	}
	normalizedPayCfg, err := sharedmodel.NormalizePlanPaymentConfig(payCfg)
	if err != nil {
		return model.PlanPersistUpdateInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", err.Error())
	}
	memberInfo := current.MembershipInfo
	if input.MembershipInfo != nil {
		memberInfo = input.MembershipInfo
	}
	pointsInfo := current.PointsInfo
	if input.PointsInfo != nil {
		pointsInfo = input.PointsInfo
	}
	planInfo, err := encodeValidatedPlanInfo(current.PlanType, memberInfo, pointsInfo)
	if err != nil {
		return model.PlanPersistUpdateInput{}, err
	}
	rawParams := current.Params
	if input.HasParams {
		rawParams = input.Params
	}
	params, err := sharedmodel.NormalizePlanParams(rawParams)
	if err != nil {
		return model.PlanPersistUpdateInput{}, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", err.Error())
	}
	return model.PlanPersistUpdateInput{
		Code:               code,
		Name:               name,
		Subtitle:           subtitle,
		Badge:              badge,
		Currency:           currency,
		PriceCents:         priceCents,
		OriginalPriceCents: origPriceCents,
		AllowCustomPrice:   allowCustomPrice,
		Status:             status,
		SortOrder:          sortOrder,
		PaymentConfig:      normalizedPayCfg,
		PlanInfo:           planInfo,
		Params:             params,
		Remark:             remark,
	}, nil
}

// validatePlanTextFields 清洗并校验套餐名称、副标题、角标、币种与备注的字符长度与格式。
func validatePlanTextFields(rawName, rawSubtitle, rawBadge, rawCurrency, rawRemark string) (string, string, string, string, string, error) {
	name := strings.TrimSpace(rawName)
	if name == "" || len([]rune(name)) > 100 {
		return "", "", "", "", "", model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "套餐名称不能为空且不超过 100 个字符")
	}
	subtitle := strings.TrimSpace(rawSubtitle)
	if len([]rune(subtitle)) > 255 {
		return "", "", "", "", "", model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "副标题不能超过 255 个字符")
	}
	badge := strings.TrimSpace(rawBadge)
	if len([]rune(badge)) > 32 {
		return "", "", "", "", "", model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "角标不能超过 32 个字符")
	}
	currency := strings.ToUpper(strings.TrimSpace(rawCurrency))
	if currency == "" {
		currency = sharedmodel.PlanDefaultCurrency
	}
	if !sharedmodel.IsValidPlanCurrency(currency) {
		return "", "", "", "", "", model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "币种需为 3~8 位大写字母（如 CNY）")
	}
	remark := strings.TrimSpace(rawRemark)
	if len([]rune(remark)) > 500 {
		return "", "", "", "", "", model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "备注不能超过 500 个字符")
	}
	return name, subtitle, badge, currency, remark, nil
}

// encodeValidatedPlanInfo 按套餐类型强校验专属权益结构并转换为 JSONB 存储 map。
func encodeValidatedPlanInfo(planType int, member *sharedmodel.MembershipPlanInfo, points *sharedmodel.PointsPlanInfo) (map[string]any, error) {
	switch planType {
	case sharedmodel.PlanTypeMembership:
		if member == nil {
			return nil, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "会员套餐必须提供有效的 planInfo")
		}
		normalized, err := sharedmodel.NormalizeMembershipPlanInfo(*member)
		if err != nil {
			return nil, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", err.Error())
		}
		return sharedmodel.MarshalPlanInfo(normalized)
	case sharedmodel.PlanTypePoints:
		if points == nil {
			return nil, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", "积分套餐必须提供有效的 planInfo")
		}
		normalized, err := sharedmodel.NormalizePointsPlanInfo(*points)
		if err != nil {
			return nil, model.NewError(model.ErrorInvalid, "INVALID_ARGUMENT", err.Error())
		}
		return sharedmodel.MarshalPlanInfo(normalized)
	default:
		return nil, model.NewError(model.ErrorInvalid, "INVALID_PLAN_TYPE", "不支持的套餐类型")
	}
}

// pickString 在局部更新时优先采用非空指针值，否则回退现有字符串。
func pickString(next *string, fallback string) string {
	if next != nil {
		return *next
	}
	return fallback
}

// pickInt 在局部更新时优先采用非空整型指针值，否则回退现有整数。
func pickInt(next *int, fallback int) int {
	if next != nil {
		return *next
	}
	return fallback
}

// pickInt64 在局部更新时优先采用非空 64 位整型指针值，否则回退现有整数。
func pickInt64(next *int64, fallback int64) int64 {
	if next != nil {
		return *next
	}
	return fallback
}
