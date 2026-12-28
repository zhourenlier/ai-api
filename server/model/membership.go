package model

import (
	"errors"
	"sort"
	"time"
)

const (
	// MembershipStatusNormal 表示默认常规会员状态（需结合 expire_at > NOW() 判断当前是否为有效会员）。
	MembershipStatusNormal = 0
	// MembershipStatusLifetime 表示永久会员状态（无需依赖 expire_at，直接判定为有效会员）。
	MembershipStatusLifetime = 1
	// MembershipStatusDisabled 表示后台禁用/冻结会员权益状态（预留，强制判定为非会员）。
	MembershipStatusDisabled = 2

	// MembershipVersionNone 表示无有效会员版本。
	MembershipVersionNone = 0
	// MembershipVersionStandard 表示标准版会员（1）。
	MembershipVersionStandard = 1
	// MembershipVersionAdvanced 表示高级版会员（2）。
	MembershipVersionAdvanced = 2
	// MembershipVersionSuper 表示超级版会员（3）。
	MembershipVersionSuper = 3
	// MembershipVersionFlagship 表示旗舰版会员（4）。
	MembershipVersionFlagship = 4

	// MembershipGrantSourceOrder 表示由订单支付成功自动生成的会员授权记录。
	MembershipGrantSourceOrder = 1
	// MembershipGrantSourceAdmin 表示由管理后台管理员手动发放的会员授权记录。
	MembershipGrantSourceAdmin = 2

	// MembershipGrantStatusActive 表示该笔会员授权记录处于有效状态。
	MembershipGrantStatusActive = 1
	// MembershipGrantStatusRevoked 表示该笔会员授权记录已因退款或管理员撤销而被回收。
	MembershipGrantStatusRevoked = 2
)

var (
	membershipVersionNames = map[int]string{
		MembershipVersionNone:     "none",
		MembershipVersionStandard: "standard",
		MembershipVersionAdvanced: "advanced",
		MembershipVersionSuper:    "super",
		MembershipVersionFlagship: "flagship",
	}
	membershipVersionLabels = map[int]string{
		MembershipVersionNone:     "非会员",
		MembershipVersionStandard: "标准",
		MembershipVersionAdvanced: "高级",
		MembershipVersionSuper:    "超级",
		MembershipVersionFlagship: "旗舰",
	}
	membershipGrantSourceLabels = map[int]string{
		MembershipGrantSourceOrder: "订单授权",
		MembershipGrantSourceAdmin: "管理员授权",
	}
)

// IsValidMembershipVersion 校验用于套餐配置或授权的会员版本数字是否处于合法范围（1~4）。
func IsValidMembershipVersion(version int) bool {
	return version >= MembershipVersionStandard && version <= MembershipVersionFlagship
}

// MembershipVersionName 返回会员版本数字对应的英文语义标识。
func MembershipVersionName(version int) string {
	if name, ok := membershipVersionNames[version]; ok {
		return name
	}
	return "unknown"
}

// MembershipVersionLabel 返回会员版本数字对应的中文展示名称（1:标准, 2:高级, 3:超级, 4:旗舰）。
func MembershipVersionLabel(version int) string {
	if label, ok := membershipVersionLabels[version]; ok {
		return label
	}
	return "未知版本"
}

// MembershipGrantSourceLabel 返回会员授权来源对应的中文展示名称。
func MembershipGrantSourceLabel(sourceType int) string {
	if label, ok := membershipGrantSourceLabels[sourceType]; ok {
		return label
	}
	return "未知来源"
}

// IsActiveMembership 根据双态规则判断用户当前是否为有效会员（status=1 永久有效；status=0 结合 expire_at > now 判定）。
func IsActiveMembership(status int, expireAt *time.Time, now time.Time) bool {
	if status == MembershipStatusLifetime {
		return true
	}
	if status == MembershipStatusNormal && expireAt != nil && expireAt.After(now) {
		return true
	}
	return false
}

// DurationToGrantedSeconds 将套餐或管理员授权的时长单位与数值折算为精确秒数（永久返回 0）。
func DurationToGrantedSeconds(unit string, value int, anchor time.Time) (int64, bool, error) {
	if !IsValidPlanDurationUnit(unit) {
		return 0, false, errors.New("invalid duration_unit")
	}
	if unit == PlanDurationUnitLifetime {
		return 0, true, nil
	}
	if value <= 0 {
		return 0, false, errors.New("duration_value must be > 0")
	}
	var end time.Time
	switch unit {
	case PlanDurationUnitDay:
		end = anchor.Add(time.Duration(value) * 24 * time.Hour)
	case PlanDurationUnitMonth:
		end = anchor.AddDate(0, value, 0)
	case PlanDurationUnitYear:
		end = anchor.AddDate(value, 0, 0)
	default:
		return 0, false, errors.New("unsupported duration_unit")
	}
	secs := int64(end.Sub(anchor).Seconds())
	if secs <= 0 {
		return 0, false, errors.New("computed granted_seconds must be > 0")
	}
	return secs, false, nil
}

// MembershipGrantSnapshot 描述参与时间线重算的单笔有效会员授权输入。
type MembershipGrantSnapshot struct {
	ID             int
	Version        int
	IsLifetime     bool
	GrantedSeconds int64
	CreatedAt      time.Time
}

// ComputedMembershipState 描述基于全部有效授权账本重算得到的用户实时会员聚合状态。
type ComputedMembershipState struct {
	Status          int
	Version         int
	StartedAt       *time.Time
	VersionExpireAt *time.Time
	ExpireAt        *time.Time
}

// ComputeMembershipState 基于用户全部有效（status=1）授权记录，按“永久最高版本优先、定期高版本优先插队、低版本剩余秒数自动顺延”规则精确重算会员状态。
// 该纯函数同时支撑新增授权、自然跨版本到期惰性降级以及退款/管理员撤销后的无损回退。
func ComputeMembershipState(grants []MembershipGrantSnapshot, now time.Time) ComputedMembershipState {
	if len(grants) == 0 {
		return ComputedMembershipState{Status: MembershipStatusNormal, Version: MembershipVersionNone}
	}

	sorted := make([]MembershipGrantSnapshot, len(grants))
	copy(sorted, grants)
	sort.Slice(sorted, func(i, j int) bool {
		if !sorted[i].CreatedAt.Equal(sorted[j].CreatedAt) {
			return sorted[i].CreatedAt.Before(sorted[j].CreatedAt)
		}
		return sorted[i].ID < sorted[j].ID
	})

	// 1. 优先检查是否存在有效永久授权：若存在则 status=1，版本取所有永久授权中的最高版本。
	lifetimeVersion := MembershipVersionNone
	var earliestStart *time.Time
	for _, g := range sorted {
		if earliestStart == nil || g.CreatedAt.Before(*earliestStart) {
			t := g.CreatedAt
			earliestStart = &t
		}
		if g.IsLifetime && g.Version > lifetimeVersion {
			lifetimeVersion = g.Version
		}
	}
	if lifetimeVersion > MembershipVersionNone {
		return ComputedMembershipState{
			Status:          MembershipStatusLifetime,
			Version:         lifetimeVersion,
			StartedAt:       earliestStart,
			VersionExpireAt: nil,
			ExpireAt:        nil,
		}
	}

	// 2. 纯定期授权：按授权发生时间推进，维护各版本剩余秒数池；始终消耗当前剩余秒数池中版本数字最大的档位。
	remaining := map[int]int64{}
	cursor := sorted[0].CreatedAt
	for _, g := range sorted {
		if g.GrantedSeconds <= 0 || !IsValidMembershipVersion(g.Version) {
			continue
		}
		if g.CreatedAt.After(cursor) {
			consumeRemainingPool(remaining, int64(g.CreatedAt.Sub(cursor).Seconds()))
			cursor = g.CreatedAt
		}
		remaining[g.Version] += g.GrantedSeconds
	}
	if now.After(cursor) {
		consumeRemainingPool(remaining, int64(now.Sub(cursor).Seconds()))
		cursor = now
	}

	activeVersion := highestRemainingVersion(remaining)
	if activeVersion == MembershipVersionNone {
		return ComputedMembershipState{Status: MembershipStatusNormal, Version: MembershipVersionNone}
	}

	var totalSecs int64
	for _, secs := range remaining {
		if secs > 0 {
			totalSecs += secs
		}
	}
	versionExpire := cursor.Add(time.Duration(remaining[activeVersion]) * time.Second)
	totalExpire := cursor.Add(time.Duration(totalSecs) * time.Second)
	return ComputedMembershipState{
		Status:          MembershipStatusNormal,
		Version:         activeVersion,
		StartedAt:       earliestStart,
		VersionExpireAt: &versionExpire,
		ExpireAt:        &totalExpire,
	}
}

// consumeRemainingPool 从高版本到低版本依次扣减已经流逝的秒数，实现高版本优先消耗、低版本自动顺延。
func consumeRemainingPool(remaining map[int]int64, elapsedSeconds int64) {
	for elapsedSeconds > 0 {
		top := highestRemainingVersion(remaining)
		if top == MembershipVersionNone {
			return
		}
		if remaining[top] <= elapsedSeconds {
			elapsedSeconds -= remaining[top]
			delete(remaining, top)
		} else {
			remaining[top] -= elapsedSeconds
			return
		}
	}
}

// highestRemainingVersion 返回剩余时长大于 0 的最高会员版本数字（4 > 3 > 2 > 1），无则返回 0。
func highestRemainingVersion(remaining map[int]int64) int {
	best := MembershipVersionNone
	for v, secs := range remaining {
		if secs > 0 && v > best {
			best = v
		}
	}
	return best
}
