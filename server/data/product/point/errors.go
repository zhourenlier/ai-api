// Package point 封装单个产品子库中的会员积分批次、跨年幂等操作凭证、按年分区流水及 FEFO 扣退核心账本引擎。
package point

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"project.com/data/product/ent"
)

var (
	// ErrInsufficientPoints 表示用户当前实时可用积分（扣除在途待扣额后）不足以完成本次扣减。
	ErrInsufficientPoints = errors.New("insufficient points")
	// ErrPointOpNotFound 表示按幂等键或操作号未找到对应的积分操作凭证记录。
	ErrPointOpNotFound = errors.New("point operation not found")
	// ErrPointOpNotSucceeded 表示原扣费操作尚在队列处理中或已失败，暂不可执行回退。
	ErrPointOpNotSucceeded = errors.New("original deduct operation is not succeeded yet")
	// ErrPointOpNotRefundable 表示目标扣减记录非业务消费扣费（如订单退款回收），禁止通过消费回退接口退还。
	ErrPointOpNotRefundable = errors.New("point operation is not a refundable consume deduct")
	// ErrPointRefundExceeded 表示本次回退积分数加上已回退积分超过原扣费总额。
	ErrPointRefundExceeded = errors.New("point refund exceeds original deducted amount")
	// ErrPointUserMismatch 表示回退或查询的目标积分操作单不属于当前用户。
	ErrPointUserMismatch = errors.New("point operation does not belong to target user")
	// ErrPointIdempotencyConflict 表示同一全表唯一 idempotencyKey 被复用于不同的操作类型或不同的业务参数。
	ErrPointIdempotencyConflict = errors.New("point idempotency key conflict with different operation or parameters")
	// ErrInvalidPointOp 表示队列消息引用的积分操作凭证不存在或不可恢复，应直接收敛为永久错误不再重试。
	ErrInvalidPointOp = errors.New("invalid or unrecoverable point operation")
	// ErrPointFreezeNotActive 表示目标预冻结单已结算或已解冻取消，不可重复结算或解冻。
	ErrPointFreezeNotActive = errors.New("point freeze operation is not active")
	// ErrPointFreezeSettleExceeded 表示实际结算积分额超过原预冻结总额。
	ErrPointFreezeSettleExceeded = errors.New("point settle amount exceeds frozen amount")
	// ErrPointOpNotRequeueable 表示目标积分操作单非滞留处理中的异步单据，不允许重推队列。
	ErrPointOpNotRequeueable = errors.New("point operation is not requeueable")
)

// BalanceSummary 描述用户在某一时刻的实时积分汇总（全部采用 0.01 积分 centi 整数单位）。
type BalanceSummary struct {
	AvailableCenti     int64
	PermanentCenti     int64
	TemporaryCenti     int64
	ActivityCenti      int64
	FrozenCenti        int64
	PendingDeductCenti int64
	NearestExpireAt    *time.Time
	NearestExpireCenti int64
}

// EnqueueResult 描述扣减、回退或发放操作写入 user_point_ops 后的受理结果。
type EnqueueResult struct {
	Op                  *ent.UserPointOp
	Duplicate           bool
	AvailableAfterCenti int64
}

// ExecuteResult 描述 Worker 消费并执行单笔 user_point_ops 后的落账结果。
type ExecuteResult struct {
	Op          *ent.UserPointOp
	AlreadyDone bool
}

// generateOpNo 生成具备可读时间前缀与 8 字节随机后缀的唯一积分操作单号（总长 32 字符，防高并发同秒碰撞）。
func generateOpNo(now time.Time) string {
	var raw [8]byte
	_, _ = rand.Read(raw[:])
	return fmt.Sprintf("PT%s%s", now.UTC().Format("20060102150405"), hex.EncodeToString(raw[:]))
}
