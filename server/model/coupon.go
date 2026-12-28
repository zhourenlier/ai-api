package model

import (
	"errors"
	"regexp"
	"slices"
	"time"
)

const (
	// CouponScopeAll 表示优惠券适用于全部套餐。
	CouponScopeAll = 0
	// CouponScopePlanTypes 表示优惠券仅适用于指定套餐类型列表。
	CouponScopePlanTypes = 1
	// CouponScopePlanIDs 表示优惠券仅适用于指定套餐 ID 列表。
	CouponScopePlanIDs = 2

	// CouponDiscountTypeFixed 表示固定减免金额券（discount_value 单位为分）。
	CouponDiscountTypeFixed = 1
	// CouponDiscountTypePercent 表示百分比折扣券（discount_value 为 1~100 的减免百分比，100 表示全免）。
	CouponDiscountTypePercent = 2

	// CouponExpireTypeDays 表示领券后按固定天数计算到期时间。
	CouponExpireTypeDays = 1
	// CouponExpireTypeFixedDate 表示使用优惠券统一固定截止日期。
	CouponExpireTypeFixedDate = 2

	// CouponStatusDisabled 表示优惠券已停用（停止新领取，已领有效券仍可使用）。
	CouponStatusDisabled = 0
	// CouponStatusEnabled 表示优惠券已启用。
	CouponStatusEnabled = 1

	// UserCouponStatusUnused 表示用户持有的优惠券尚未使用。
	UserCouponStatusUnused = 0
	// UserCouponStatusLocked 表示优惠券已被未支付临时订单绑定占用（3天清理时不回退）。
	UserCouponStatusLocked = 1
	// UserCouponStatusUsed 表示优惠券已在正式支付订单中完成核销。
	UserCouponStatusUsed = 2
	// UserCouponStatusInvalid 表示优惠券已失效（未付单3天清理失效或管理员单张作废）。
	UserCouponStatusInvalid = 3

	// CouponUsageStatusUsed 表示该笔使用记录为有效已核销状态。
	CouponUsageStatusUsed = 1
	// CouponUsageStatusRefunded 表示该笔使用记录对应的订单已退款且优惠券已原路退回。
	CouponUsageStatusRefunded = 2
)

var (
	couponCodePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{2,64}$`)

	couponScopeLabels = map[int]string{
		CouponScopeAll:       "全部套餐",
		CouponScopePlanTypes: "指定套餐类型",
		CouponScopePlanIDs:   "指定套餐",
	}
	couponDiscountTypeLabels = map[int]string{
		CouponDiscountTypeFixed:   "固定立减",
		CouponDiscountTypePercent: "百分比折扣",
	}
	userCouponStatusLabels = map[int]string{
		UserCouponStatusUnused:  "未使用",
		UserCouponStatusLocked:  "订单占用中",
		UserCouponStatusUsed:    "已使用",
		UserCouponStatusInvalid: "已失效",
	}
)

// IsValidCouponCode 校验优惠券编码是否符合 2~64 位字母、数字、下划线或短横线规范。
func IsValidCouponCode(code string) bool {
	return couponCodePattern.MatchString(code)
}

// IsValidCouponScopeType 校验优惠券适用范围类型是否合法（0~2）。
func IsValidCouponScopeType(scopeType int) bool {
	_, ok := couponScopeLabels[scopeType]
	return ok
}

// IsValidCouponDiscountType 校验优惠券优惠类型是否合法（1=固定立减，2=百分比折扣）。
func IsValidCouponDiscountType(discountType int) bool {
	_, ok := couponDiscountTypeLabels[discountType]
	return ok
}

// IsValidCouponExpireType 校验优惠券有效期模式是否合法（1=领后天数，2=固定截止日期）。
func IsValidCouponExpireType(expireType int) bool {
	return expireType == CouponExpireTypeDays || expireType == CouponExpireTypeFixedDate
}

// IsValidCouponStatus 校验优惠券模板启停状态是否合法（0=禁用，1=启用）。
func IsValidCouponStatus(status int) bool {
	return status == CouponStatusDisabled || status == CouponStatusEnabled
}

// CouponScopeLabel 返回优惠券适用范围对应的中文展示名。
func CouponScopeLabel(scopeType int) string {
	if label, ok := couponScopeLabels[scopeType]; ok {
		return label
	}
	return "未知范围"
}

// CouponDiscountTypeLabel 返回优惠券优惠类型对应的中文展示名。
func CouponDiscountTypeLabel(discountType int) string {
	if label, ok := couponDiscountTypeLabels[discountType]; ok {
		return label
	}
	return "未知优惠"
}

// UserCouponStatusLabel 返回用户持券状态对应的中文展示名。
func UserCouponStatusLabel(status int) string {
	if label, ok := userCouponStatusLabels[status]; ok {
		return label
	}
	return "未知状态"
}

// CouponRule 描述用于校验适用性与计算减免金额的优惠券核心规则字段。
type CouponRule struct {
	ScopeType      int
	PlanTypes      []int
	PlanIDs        []int
	DiscountType   int
	DiscountValue  int64
	MinAmountCents int64
}

// ValidateCouponRule 校验优惠券模板的核心适用范围、折扣值、有效期与库存边界是否合法。
func ValidateCouponRule(rule CouponRule, expireType, expireDays int, expireAt *time.Time, totalCount, perUserLimit int) error {
	if !IsValidCouponScopeType(rule.ScopeType) {
		return errors.New("invalid coupon scope_type")
	}
	if rule.ScopeType == CouponScopePlanTypes && len(rule.PlanTypes) == 0 {
		return errors.New("plan_types is required when scope_type is plan_types")
	}
	if rule.ScopeType == CouponScopePlanIDs && len(rule.PlanIDs) == 0 {
		return errors.New("plan_ids is required when scope_type is plan_ids")
	}
	if !IsValidCouponDiscountType(rule.DiscountType) {
		return errors.New("invalid coupon discount_type")
	}
	if rule.DiscountType == CouponDiscountTypeFixed && rule.DiscountValue <= 0 {
		return errors.New("fixed discount_value must be > 0")
	}
	if rule.DiscountType == CouponDiscountTypePercent && (rule.DiscountValue < 1 || rule.DiscountValue > 100) {
		return errors.New("percent discount_value must be in 1..100")
	}
	if rule.MinAmountCents < 0 {
		return errors.New("min_amount_cents must be >= 0")
	}
	if !IsValidCouponExpireType(expireType) {
		return errors.New("invalid coupon expire_type")
	}
	if expireType == CouponExpireTypeDays && expireDays <= 0 {
		return errors.New("expire_days must be > 0 when expire_type is relative days")
	}
	if expireType == CouponExpireTypeFixedDate && (expireAt == nil || expireAt.IsZero()) {
		return errors.New("expire_at is required when expire_type is fixed date")
	}
	if totalCount < 0 {
		return errors.New("total_count must be >= 0")
	}
	if perUserLimit < 1 {
		return errors.New("per_user_limit must be >= 1")
	}
	return nil
}

// MatchesPlan 判断给定优惠券规则是否适用于目标套餐类型与套餐 ID。
func (r CouponRule) MatchesPlan(planType, planID int) bool {
	switch r.ScopeType {
	case CouponScopeAll:
		return true
	case CouponScopePlanTypes:
		return slices.Contains(r.PlanTypes, planType)
	case CouponScopePlanIDs:
		return slices.Contains(r.PlanIDs, planID)
	default:
		return false
	}
}

// CalculateCouponDiscount 基于单套餐订单金额计算优惠券实际减免金额与最终应付金额（减免金额封顶不超过订单金额，杜绝负数）。
func CalculateCouponDiscount(rule CouponRule, planType, planID int, orderAmountCents int64) (discountCents, payableCents int64, err error) {
	if orderAmountCents < 0 {
		return 0, 0, errors.New("order_amount_cents must be >= 0")
	}
	if !rule.MatchesPlan(planType, planID) {
		return 0, orderAmountCents, errors.New("coupon does not apply to target plan")
	}
	if rule.MinAmountCents > 0 && orderAmountCents < rule.MinAmountCents {
		return 0, orderAmountCents, errors.New("order amount below coupon minimum spend")
	}
	var rawDiscount int64
	switch rule.DiscountType {
	case CouponDiscountTypeFixed:
		rawDiscount = rule.DiscountValue
	case CouponDiscountTypePercent:
		if rule.DiscountValue >= 100 {
			rawDiscount = orderAmountCents
		} else {
			rawDiscount = (orderAmountCents * rule.DiscountValue) / 100
		}
	default:
		return 0, orderAmountCents, errors.New("unsupported coupon discount_type")
	}
	if rawDiscount < 0 {
		rawDiscount = 0
	}
	if rawDiscount > orderAmountCents {
		rawDiscount = orderAmountCents
	}
	return rawDiscount, orderAmountCents - rawDiscount, nil
}

// ResolveUserCouponExpireAt 根据优惠券有效期模式与领券时刻计算该张用户券的精确到期时间。
func ResolveUserCouponExpireAt(claimedAt time.Time, expireType, expireDays int, fixedExpireAt *time.Time) (time.Time, error) {
	if expireType == CouponExpireTypeDays {
		if expireDays <= 0 {
			return time.Time{}, errors.New("expire_days must be > 0")
		}
		return claimedAt.Add(time.Duration(expireDays) * 24 * time.Hour), nil
	}
	if expireType == CouponExpireTypeFixedDate {
		if fixedExpireAt == nil || fixedExpireAt.IsZero() {
			return time.Time{}, errors.New("fixed expire_at is required")
		}
		return *fixedExpireAt, nil
	}
	return time.Time{}, errors.New("invalid expire_type")
}
