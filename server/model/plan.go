package model

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

const (
	// PlanTypeMembership 表示会员套餐类型（包含会员等级、授权时长与可选额外赠送积分）。
	PlanTypeMembership = 1
	// PlanTypePoints 表示积分套餐类型（包含基础积分数、可选额外赠送积分与有效期天数）。
	PlanTypePoints = 2

	// PlanStatusDisabled 表示套餐已禁用（下架状态，不对客户端下发）。
	PlanStatusDisabled = 0
	// PlanStatusEnabled 表示套餐已启用（上架状态，允许客户端查询与后续下单）。
	PlanStatusEnabled = 1

	// PlanDurationUnitDay 表示按天计算会员授权时长。
	PlanDurationUnitDay = "day"
	// PlanDurationUnitMonth 表示按月计算会员授权时长。
	PlanDurationUnitMonth = "month"
	// PlanDurationUnitYear 表示按年计算会员授权时长。
	PlanDurationUnitYear = "year"
	// PlanDurationUnitLifetime 表示永久有效（终身买断型会员）。
	PlanDurationUnitLifetime = "lifetime"

	// PlanDefaultCurrency 表示套餐默认结算币种。
	PlanDefaultCurrency = "CNY"
	// PlanDefaultSortOrder 表示套餐默认列表排序权重（升序，数值越小越靠前）。
	PlanDefaultSortOrder = 100
	// PlanDefaultMembershipLevel 表示会员套餐保留等级字段的默认值（不做会员授权）。
	PlanDefaultMembershipLevel = 1
	// PlanDefaultMembershipVersion 表示会员套餐默认版本数字（1=标准）。
	PlanDefaultMembershipVersion = MembershipVersionStandard
	// PlanMaxParamsBytes 表示套餐自定义扩展参数 params 的 JSON 序列化最大字节数（16KB）。
	PlanMaxParamsBytes = 16 * 1024
)

var (
	planCodePattern     = regexp.MustCompile(`^[a-zA-Z0-9_-]{2,64}$`)
	planCurrencyPattern = regexp.MustCompile(`^[A-Z]{3,8}$`)

	planTypeNames = map[int]string{
		PlanTypeMembership: "membership",
		PlanTypePoints:     "points",
	}
	planTypeLabels = map[int]string{
		PlanTypeMembership: "会员套餐",
		PlanTypePoints:     "积分套餐",
	}
	planStatusNames = map[int]string{
		PlanStatusDisabled: "disabled",
		PlanStatusEnabled:  "enabled",
	}
	planStatusLabels = map[int]string{
		PlanStatusDisabled: "已禁用",
		PlanStatusEnabled:  "已启用",
	}
)

// PlanPaymentConfig 描述套餐的支付公共扩展字段，在 PostgreSQL 中以 JSONB 存储并对高频通道字段建立二级索引。
type PlanPaymentConfig struct {
	WechatMchID      string `json:"wechat_mch_id,omitempty"`
	AlipayMchID      string `json:"alipay_mch_id,omitempty"`
	IOSProductID     string `json:"ios_product_id,omitempty"`
	AndroidProductID string `json:"android_product_id,omitempty"`
	AutoRenew        bool   `json:"auto_renew,omitempty"`
}

// MembershipPlanInfo 描述会员套餐专属的权益配置（plan_type = 1）；会员授权仅按 Version（1~4）生效，Level 仅保留兼容字段，BonusPoints 兼容最多 2 位小数。
type MembershipPlanInfo struct {
	Version       int         `json:"version"`
	Level         int         `json:"level"`
	DurationUnit  string      `json:"duration_unit"`
	DurationValue int         `json:"duration_value"`
	BonusPoints   PointAmount `json:"bonus_points"`
}

// PointsPlanInfo 描述积分套餐专属的权益配置（plan_type = 2），Points 与 BonusPoints 均兼容最多 2 位小数。
// BonusExpireDays 为 nil 时向后兼容跟随 ExpireDays；设为 0 表示赠送积分永久有效，>0 表示赠送积分按独立天数建立临时批次。
type PointsPlanInfo struct {
	Points          PointAmount `json:"points"`
	BonusPoints     PointAmount `json:"bonus_points"`
	ExpireDays      int         `json:"expire_days"`
	BonusExpireDays *int        `json:"bonus_expire_days,omitempty"`
}

// EffectiveBonusExpireDays 返回积分套餐赠送积分实际生效的有效天数（未独立指定时跟随基础积分 ExpireDays）。
func (info PointsPlanInfo) EffectiveBonusExpireDays() int {
	if info.BonusExpireDays != nil {
		return *info.BonusExpireDays
	}
	return info.ExpireDays
}

// IsValidPlanType 校验套餐类型是否处于当前开放范围（1=会员套餐，2=积分套餐）。
func IsValidPlanType(planType int) bool {
	_, ok := planTypeNames[planType]
	return ok
}

// IsValidPlanStatus 校验套餐启用状态是否合法（0=禁用，1=启用）。
func IsValidPlanStatus(status int) bool {
	_, ok := planStatusNames[status]
	return ok
}

// IsValidPlanCode 校验套餐业务编码是否符合 2~64 位字母、数字、下划线或短横线规范。
func IsValidPlanCode(code string) bool {
	return planCodePattern.MatchString(code)
}

// IsValidPlanCurrency 校验套餐币种编码是否符合 3~8 位大写字母规范（如 CNY、USD）。
func IsValidPlanCurrency(currency string) bool {
	return planCurrencyPattern.MatchString(currency)
}

// IsValidPlanDurationUnit 校验会员套餐授权时长单位是否合法（day / month / year / lifetime）。
func IsValidPlanDurationUnit(unit string) bool {
	switch unit {
	case PlanDurationUnitDay, PlanDurationUnitMonth, PlanDurationUnitYear, PlanDurationUnitLifetime:
		return true
	default:
		return false
	}
}

// PlanTypeName 返回套餐类型对应的英文语义名，未知值返回 unknown。
func PlanTypeName(planType int) string {
	if name, ok := planTypeNames[planType]; ok {
		return name
	}
	return "unknown"
}

// PlanTypeLabel 返回套餐类型对应的中文展示名，未知值返回未知类型。
func PlanTypeLabel(planType int) string {
	if label, ok := planTypeLabels[planType]; ok {
		return label
	}
	return "未知类型"
}

// PlanStatusName 返回套餐状态对应的英文语义名，未知值返回 unknown。
func PlanStatusName(status int) string {
	if name, ok := planStatusNames[status]; ok {
		return name
	}
	return "unknown"
}

// PlanStatusLabel 返回套餐状态对应的中文展示名，未知值返回未知状态。
func PlanStatusLabel(status int) string {
	if label, ok := planStatusLabels[status]; ok {
		return label
	}
	return "未知状态"
}

// NormalizePlanPaymentConfig 清洗支付公共扩展字段的首尾空白并校验各通道标识长度上限。
func NormalizePlanPaymentConfig(cfg PlanPaymentConfig) (PlanPaymentConfig, error) {
	out := PlanPaymentConfig{
		WechatMchID:      strings.TrimSpace(cfg.WechatMchID),
		AlipayMchID:      strings.TrimSpace(cfg.AlipayMchID),
		IOSProductID:     strings.TrimSpace(cfg.IOSProductID),
		AndroidProductID: strings.TrimSpace(cfg.AndroidProductID),
		AutoRenew:        cfg.AutoRenew,
	}
	if len(out.WechatMchID) > 64 {
		return PlanPaymentConfig{}, errors.New("wechat_mch_id length must be <= 64")
	}
	if len(out.AlipayMchID) > 64 {
		return PlanPaymentConfig{}, errors.New("alipay_mch_id length must be <= 64")
	}
	if len(out.IOSProductID) > 128 {
		return PlanPaymentConfig{}, errors.New("ios_product_id length must be <= 128")
	}
	if len(out.AndroidProductID) > 128 {
		return PlanPaymentConfig{}, errors.New("android_product_id length must be <= 128")
	}
	return out, nil
}

// ValidatePlanPricing 校验套餐售价与划线价合法性（均为非负整数分，划线价非 0 时不得低于售价）。
func ValidatePlanPricing(priceCents, originalPriceCents int64) error {
	if priceCents < 0 {
		return errors.New("price_cents must be >= 0")
	}
	if originalPriceCents < 0 {
		return errors.New("original_price_cents must be >= 0")
	}
	if originalPriceCents > 0 && originalPriceCents < priceCents {
		return errors.New("original_price_cents must be 0 or >= price_cents")
	}
	return nil
}

// NormalizeMembershipPlanInfo 归一化并校验会员套餐权益配置（自动兼容存量缺失版本为 1=标准，并校验时长与赠分边界）。
func NormalizeMembershipPlanInfo(info MembershipPlanInfo) (MembershipPlanInfo, error) {
	if info.Version == 0 {
		info.Version = PlanDefaultMembershipVersion
	}
	if !IsValidMembershipVersion(info.Version) {
		return MembershipPlanInfo{}, errors.New("membership version must be 1..4")
	}
	if info.Level == 0 {
		info.Level = PlanDefaultMembershipLevel
	}
	if info.Level < 1 {
		return MembershipPlanInfo{}, errors.New("membership level must be >= 1")
	}
	info.DurationUnit = strings.ToLower(strings.TrimSpace(info.DurationUnit))
	if !IsValidPlanDurationUnit(info.DurationUnit) {
		return MembershipPlanInfo{}, errors.New("invalid membership duration_unit")
	}
	if info.DurationUnit == PlanDurationUnitLifetime {
		info.DurationValue = 0
	} else if info.DurationValue <= 0 {
		return MembershipPlanInfo{}, errors.New("membership duration_value must be > 0")
	}
	if info.BonusPoints < 0 {
		return MembershipPlanInfo{}, errors.New("membership bonus_points must be >= 0")
	}
	return info, nil
}

// NormalizePointsPlanInfo 校验积分套餐权益配置（基础积分必须为正，赠分与有效天数非负且总积分不超过安全上限）。
func NormalizePointsPlanInfo(info PointsPlanInfo) (PointsPlanInfo, error) {
	if info.Points <= 0 {
		return PointsPlanInfo{}, errors.New("points must be > 0")
	}
	if info.BonusPoints < 0 {
		return PointsPlanInfo{}, errors.New("points bonus_points must be >= 0")
	}
	if info.Points.Centi()+info.BonusPoints.Centi() > MaxPointCenti {
		return PointsPlanInfo{}, errors.New("points + bonus_points exceeds max allowed limit")
	}
	if info.ExpireDays < 0 {
		return PointsPlanInfo{}, errors.New("points expire_days must be >= 0")
	}
	if info.BonusExpireDays != nil && *info.BonusExpireDays < 0 {
		return PointsPlanInfo{}, errors.New("points bonus_expire_days must be >= 0")
	}
	return info, nil
}

// NormalizePlanParams 归一化套餐自定义扩展参数（nil 转空对象）并限制 JSON 序列化体积不超过 16KB。
func NormalizePlanParams(params map[string]any) (map[string]any, error) {
	if params == nil {
		return map[string]any{}, nil
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, errors.New("params must be a valid json object")
	}
	if len(raw) > PlanMaxParamsBytes {
		return nil, errors.New("params payload exceeds 16KB limit")
	}
	return params, nil
}

// MarshalPlanInfo 将强类型套餐权益对象序列化为 JSONB 存储 map，并使用 UseNumber 保留 64 位整数精度。
func MarshalPlanInfo(info any) (map[string]any, error) {
	raw, err := json.Marshal(info)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var out map[string]any
	if err := decoder.Decode(&out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

// DecodeMembershipPlanInfo 将存储态 plan_info map 解码为强类型会员套餐权益结构体。
func DecodeMembershipPlanInfo(raw map[string]any) (MembershipPlanInfo, error) {
	if len(raw) == 0 {
		return MembershipPlanInfo{}, errors.New("empty membership plan_info")
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return MembershipPlanInfo{}, err
	}
	var out MembershipPlanInfo
	if err := json.Unmarshal(encoded, &out); err != nil {
		return MembershipPlanInfo{}, err
	}
	return NormalizeMembershipPlanInfo(out)
}

// DecodePointsPlanInfo 将存储态 plan_info map 解码为强类型积分套餐权益结构体。
func DecodePointsPlanInfo(raw map[string]any) (PointsPlanInfo, error) {
	if len(raw) == 0 {
		return PointsPlanInfo{}, errors.New("empty points plan_info")
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return PointsPlanInfo{}, err
	}
	var out PointsPlanInfo
	if err := json.Unmarshal(encoded, &out); err != nil {
		return PointsPlanInfo{}, err
	}
	return NormalizePointsPlanInfo(out)
}
