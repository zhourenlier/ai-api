package model

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// PointScale 定义积分定点整数缩放倍数（100 表示 1.00 积分，1 表示最小单位 0.01 积分）。
	PointScale int64 = 100
	// MaxPointCenti 限制单笔/单桶积分上限为 90 万亿积分（9e15 centi），兼顾 int64 安全与前端 JS Number.MAX_SAFE_INTEGER 零精度损失。
	MaxPointCenti int64 = 9_000_000_000_000_000
)

var (
	// ErrInvalidPointsFormat 表示积分格式非法（非有效非负十进制数或含科学计数法）。
	ErrInvalidPointsFormat = errors.New("invalid points format")
	// ErrInvalidPointsPrecision 表示积分小数位超过允许的 2 位上限（严禁静默四舍五入）。
	ErrInvalidPointsPrecision = errors.New("points support at most 2 decimal places")
	// ErrPointsOutOfRange 表示积分数值为负或超过安全上限。
	ErrPointsOutOfRange = errors.New("points out of allowed range")
)

// PointAmount 表示以 0.01 积分为最小单位的定点非负积分值（例如 100 = 1 积分，1255 = 12.55 积分）。
// JSON 反序列化同时兼容数字（12.55 / 100）与字符串（"12.55"），全程零 float64 运算；序列化输出最简精确 JSON 数字字面量。
type PointAmount int64

// PointAmountFromCenti 将底层 centi 整数封装为 PointAmount。
func PointAmountFromCenti(centi int64) PointAmount {
	return PointAmount(centi)
}

// Centi 返回该积分值对应的底层 0.01 积分整数单位。
func (p PointAmount) Centi() int64 {
	return int64(p)
}

// String 返回去除多余尾零的十进制展示字符串（如 10000 -> "100"，1250 -> "12.5"，5 -> "0.05"）。
func (p PointAmount) String() string {
	return FormatPointCenti(int64(p))
}

// MarshalJSON 将定点积分序列化为精确的 JSON 十进制数字字面量（零浮点误差）。
func (p PointAmount) MarshalJSON() ([]byte, error) {
	return []byte(FormatPointCenti(int64(p))), nil
}

// UnmarshalJSON 将 JSON 数字或字符串按纯十进制字符无损解析为定点积分，超过 2 位小数明确拒绝。
func (p *PointAmount) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*p = 0
		return nil
	}
	raw := string(trimmed)
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		unquoted, err := strconv.Unquote(raw)
		if err != nil {
			return ErrInvalidPointsFormat
		}
		raw = unquoted
	}
	centi, err := ParsePointCenti(raw)
	if err != nil {
		return err
	}
	*p = PointAmount(centi)
	return nil
}

// ParsePointCenti 按纯十进制字符串解析积分并转换为 centi 整数（最多 2 位小数，禁止负数与科学计数法）。
func ParsePointCenti(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, ErrInvalidPointsFormat
	}
	if strings.HasPrefix(s, "-") {
		return 0, ErrPointsOutOfRange
	}
	if strings.HasPrefix(s, "+") {
		s = strings.TrimPrefix(s, "+")
	}
	if s == "" || strings.ContainsAny(s, "eE ") {
		return 0, ErrInvalidPointsFormat
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return 0, ErrInvalidPointsFormat
	}
	intPartStr := parts[0]
	fracPartStr := ""
	if len(parts) == 2 {
		fracPartStr = parts[1]
	}
	if intPartStr == "" && fracPartStr == "" {
		return 0, ErrInvalidPointsFormat
	}
	if !isAllDigits(intPartStr) || !isAllDigits(fracPartStr) {
		return 0, ErrInvalidPointsFormat
	}
	if len(fracPartStr) > 2 {
		return 0, ErrInvalidPointsPrecision
	}
	var intPart int64
	if intPartStr != "" {
		parsed, err := strconv.ParseInt(intPartStr, 10, 64)
		if err != nil {
			return 0, ErrPointsOutOfRange
		}
		intPart = parsed
	}
	if intPart > MaxPointCenti/PointScale {
		return 0, ErrPointsOutOfRange
	}
	var fracPart int64
	switch len(fracPartStr) {
	case 1:
		fracPart = int64(fracPartStr[0]-'0') * 10
	case 2:
		fracPart = int64(fracPartStr[0]-'0')*10 + int64(fracPartStr[1]-'0')
	}
	total := intPart*PointScale + fracPart
	if total < 0 || total > MaxPointCenti {
		return 0, ErrPointsOutOfRange
	}
	return total, nil
}

// FormatPointCenti 将底层 centi 整数格式化为最简十进制字符串（例如 10000 -> "100"，1250 -> "12.5"，5 -> "0.05"）。
func FormatPointCenti(centi int64) string {
	sign := ""
	if centi < 0 {
		sign = "-"
		centi = -centi
	}
	intPart := centi / PointScale
	fracPart := centi % PointScale
	if fracPart == 0 {
		return fmt.Sprintf("%s%d", sign, intPart)
	}
	if fracPart%10 == 0 {
		return fmt.Sprintf("%s%d.%d", sign, intPart, fracPart/10)
	}
	return fmt.Sprintf("%s%d.%02d", sign, intPart, fracPart)
}

// isAllDigits 判断字符串是否全部由 ASCII 数字字符组成（空串返回 true，交由调用方判空）。
func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

const (
	// PointTypePermanent 表示永久积分（每用户物理唯一 1 条记录，永不过期）。
	PointTypePermanent = 1
	// PointTypeTemporary 表示临时积分（可多条批次记录，按 expire_at 到期失效）。
	PointTypeTemporary = 2

	// PointBizPlanPurchase 表示购买积分套餐获得的基础积分。
	PointBizPlanPurchase = 1
	// PointBizPlanBonus 表示购买会员套餐或积分套餐附赠的积分。
	PointBizPlanBonus = 2
	// PointBizSystemGrant 表示系统或后台管理员手动发放/核减的积分。
	PointBizSystemGrant = 3
	// PointBizActivity 表示活动积分（单用户唯一 1 条临时池，受上限封顶与每次增加刷新有效期控制）。
	PointBizActivity = 4
	// PointBizConsume 表示业务消费扣减积分。
	PointBizConsume = 5
	// PointBizRefund 表示消费扣减的原路回退积分。
	PointBizRefund = 6
	// PointBizOrderRefund 表示订单退款触发的积分回收。
	PointBizOrderRefund = 7
	// PointBizExpire 表示临时或活动积分自然到期归零。
	PointBizExpire = 8
	// PointBizAdminDeduct 表示管理后台管理员手动核减或冲正扣除积分。
	PointBizAdminDeduct = 9
	// PointBizUserCancel 表示用户账号注销时剩余有效积分清零作废。
	PointBizUserCancel = 10

	// PointBucketStatusActive 表示积分批次记录处于有效活跃状态。
	PointBucketStatusActive = 1
	// PointBucketStatusExpired 表示临时积分批次已到期归零。
	PointBucketStatusExpired = 2
	// PointBucketStatusExhausted 表示临时积分批次余额已耗尽或已被回收。
	PointBucketStatusExhausted = 3

	// PointOpTypeDeduct 表示扣减积分操作。
	PointOpTypeDeduct = 1
	// PointOpTypeRefund 表示原路回退积分操作。
	PointOpTypeRefund = 2
	// PointOpTypeGrant 表示发放积分操作。
	PointOpTypeGrant = 3
	// PointOpTypeFreeze 表示两阶段预冻结积分操作。
	PointOpTypeFreeze = 4
	// PointOpTypeSettle 表示两阶段预冻结按实消耗确认结算操作。
	PointOpTypeSettle = 5
	// PointOpTypeUnfreeze 表示两阶段预冻结取消解冻操作。
	PointOpTypeUnfreeze = 6

	// PointOpStatusPending 表示积分操作单已受理并进入队列等待异步落账。
	PointOpStatusPending = 1
	// PointOpStatusSucceeded 表示积分操作单已完成落账与流水写入（冻结单已结算也归为此终态）。
	PointOpStatusSucceeded = 2
	// PointOpStatusFailed 表示积分操作单执行失败已取消。
	PointOpStatusFailed = 3
	// PointOpStatusFrozen 表示两阶段预冻结单当前处于生效冻结中，等待确认结算或解冻。
	PointOpStatusFrozen = 4
	// PointOpStatusCancelled 表示两阶段预冻结单已主动解冻或超时自动释放取消。
	PointOpStatusCancelled = 5

	// PointDirectionIn 表示积分增加（+）。
	PointDirectionIn = 1
	// PointDirectionOut 表示积分扣减（-）。
	PointDirectionOut = 2

	// PointOperatorSystem 表示由系统或受信任内部子系统发起的积分变动。
	PointOperatorSystem = 1
	// PointOperatorAdmin 表示由管理后台管理员发起的积分变动。
	PointOperatorAdmin = 2
	// PointOperatorScheduler 表示由后台定时清理/到期任务发起的积分变动。
	PointOperatorScheduler = 3
)

var (
	pointIdempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

	pointTypeLabels = map[int]string{
		PointTypePermanent: "永久积分",
		PointTypeTemporary: "临时积分",
	}
	pointBizTypeLabels = map[int]string{
		PointBizPlanPurchase: "套餐购买",
		PointBizPlanBonus:    "套餐赠送",
		PointBizSystemGrant:  "系统发放",
		PointBizActivity:     "活动积分",
		PointBizConsume:      "业务消费",
		PointBizRefund:       "消费回退",
		PointBizOrderRefund:  "订单退款回收",
		PointBizExpire:       "到期失效",
		PointBizAdminDeduct:  "后台核减",
		PointBizUserCancel:   "账号注销清零",
	}
	pointOpTypeNames = map[int]string{
		PointOpTypeDeduct:   "deduct",
		PointOpTypeRefund:   "refund",
		PointOpTypeGrant:    "grant",
		PointOpTypeFreeze:   "freeze",
		PointOpTypeSettle:   "settle",
		PointOpTypeUnfreeze: "unfreeze",
	}
	pointOpStatusLabels = map[int]string{
		PointOpStatusPending:   "处理中",
		PointOpStatusSucceeded: "已完成",
		PointOpStatusFailed:    "已失败",
		PointOpStatusFrozen:    "已冻结",
		PointOpStatusCancelled: "已解冻取消",
	}
)

// PointAllocation 描述单笔扣减或回退操作在某个具体 user_points 批次记录上的精确拆分额度（单位 0.01 积分）。
type PointAllocation struct {
	BucketID    int   `json:"bucket_id"`
	PointType   int   `json:"point_type"`
	BizType     int   `json:"biz_type"`
	PointsCenti int64 `json:"points_centi"`
}

// IsValidPointType 校验积分性质枚举是否合法（1=永久，2=临时）。
func IsValidPointType(pointType int) bool {
	return pointType == PointTypePermanent || pointType == PointTypeTemporary
}

// IsValidPointGrantBizType 校验积分发放允许的业务来源类型（套餐购买、套餐赠送、系统发放、活动积分）。
func IsValidPointGrantBizType(bizType int) bool {
	switch bizType {
	case PointBizPlanPurchase, PointBizPlanBonus, PointBizSystemGrant, PointBizActivity:
		return true
	default:
		return false
	}
}

// IsValidPointIdempotencyKey 校验积分操作幂等字符串格式（1~128 位字母、数字、下划线、点、冒号或短横线）。
func IsValidPointIdempotencyKey(key string) bool {
	return pointIdempotencyKeyPattern.MatchString(strings.TrimSpace(key))
}

// PointTypeLabel 返回积分性质对应的中文展示名。
func PointTypeLabel(pointType int) string {
	if label, ok := pointTypeLabels[pointType]; ok {
		return label
	}
	return "未知类型"
}

// PointBizTypeLabel 返回积分业务类型对应的中文展示名。
func PointBizTypeLabel(bizType int) string {
	if label, ok := pointBizTypeLabels[bizType]; ok {
		return label
	}
	return "其他"
}

// PointOpTypeName 返回积分操作类型对应的英文语义标识（deduct / refund / grant / freeze / settle / unfreeze）。
func PointOpTypeName(opType int) string {
	if name, ok := pointOpTypeNames[opType]; ok {
		return name
	}
	return "unknown"
}

// IsValidPointOpType 校验积分操作单类型枚举是否合法（1~6）。
func IsValidPointOpType(opType int) bool {
	_, ok := pointOpTypeNames[opType]
	return ok
}

// PointOpStatusLabel 返回积分操作单状态对应的中文展示名。
func PointOpStatusLabel(status int) string {
	if label, ok := pointOpStatusLabels[status]; ok {
		return label
	}
	return "未知状态"
}

// IsPointBucketAvailable 判断单条积分批次记录在当前时刻是否有效可用（永久恒有效；临时需未过期且余额 > 0）。
func IsPointBucketAvailable(pointType int, balanceCenti int64, expireAt *time.Time, now time.Time) bool {
	if balanceCenti <= 0 {
		return false
	}
	if pointType == PointTypePermanent {
		return true
	}
	return expireAt != nil && expireAt.After(now)
}

// ComputeActivityGrant 计算活动积分在持有上限与有效期刷新规则下的实际入账额与新过期时间。
// 若旧活动积分已过期（expireAt <= now），先返回 expiredOldCenti 供调用方记录到期失效流水，再基于 0 累加新积分。
func ComputeActivityGrant(
	currentCenti int64,
	currentExpireAt *time.Time,
	addCenti int64,
	maxCenti int64,
	expireDays int,
	now time.Time,
) (expiredOldCenti int64, actualAddCenti int64, newBalanceCenti int64, newExpireAt time.Time) {
	effectiveBalance := currentCenti
	hasUnexpired := currentExpireAt != nil && currentExpireAt.After(now)
	if !hasUnexpired && currentCenti > 0 {
		expiredOldCenti = currentCenti
		effectiveBalance = 0
	}
	if maxCenti <= 0 || addCenti <= 0 {
		if hasUnexpired {
			return expiredOldCenti, 0, effectiveBalance, *currentExpireAt
		}
		return expiredOldCenti, 0, effectiveBalance, time.Time{}
	}
	allowCenti := maxCenti - effectiveBalance
	if allowCenti <= 0 {
		if hasUnexpired {
			return expiredOldCenti, 0, effectiveBalance, *currentExpireAt
		}
		return expiredOldCenti, 0, effectiveBalance, time.Time{}
	}
	actualAddCenti = addCenti
	if actualAddCenti > allowCenti {
		actualAddCenti = allowCenti
	}
	newBalanceCenti = effectiveBalance + actualAddCenti
	if expireDays <= 0 {
		expireDays = DefaultActivityPointsExpireDays
	}
	candidateExpire := now.AddDate(0, 0, expireDays)
	if hasUnexpired && currentExpireAt.After(candidateExpire) {
		newExpireAt = *currentExpireAt
	} else {
		newExpireAt = candidateExpire
	}
	return expiredOldCenti, actualAddCenti, newBalanceCenti, newExpireAt
}
