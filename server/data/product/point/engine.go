package point

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/predicate"
	"project.com/data/product/ent/userpoint"
	"project.com/data/product/ent/userpointop"
	sharedmodel "project.com/model"
)

// ActivitySettingLoader 定义按需加载活动积分上限与有效天数配置的回调（仅活动积分发放时触发，避免扣减/回退多查 DB）。
type ActivitySettingLoader func(ctx context.Context) (sharedmodel.PointsSetting, error)

// ExecuteOpTx 在产品子库单一事务内执行队列投递的积分操作单（扣减 FEFO 拆桶、原路回退或活动/常规发放）并写入当年独立分表流水。
func ExecuteOpTx(
	ctx context.Context,
	client *ent.Client,
	sqlDB *stdsql.DB,
	opID int,
	loadActivitySetting ActivitySettingLoader,
	now time.Time,
) (ExecuteResult, error) {
	op, err := client.UserPointOp.Query().
		Where(
			userpointop.IDEQ(opID),
			predicate.UserPointOp(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return ExecuteResult{}, fmt.Errorf("%w: op %d not found", ErrInvalidPointOp, opID)
		}
		return ExecuteResult{}, err
	}
	if op.Status != sharedmodel.PointOpStatusPending {
		return ExecuteResult{Op: op, AlreadyDone: true}, nil
	}
	if err := NewUserPointProvider(client).LockUserAnchor(ctx, op.UserID); err != nil {
		if ent.IsNotFound(err) {
			return failPointOpTx(ctx, client, op, "目标用户不存在", now)
		}
		return ExecuteResult{}, err
	}
	switch op.OpType {
	case sharedmodel.PointOpTypeDeduct:
		return executeDeductOpTx(ctx, client, sqlDB, op, now)
	case sharedmodel.PointOpTypeRefund:
		return executeRefundOpTx(ctx, client, sqlDB, op, now)
	case sharedmodel.PointOpTypeGrant:
		return executeGrantOpTx(ctx, client, sqlDB, op, loadActivitySetting, now)
	default:
		return failPointOpTx(ctx, client, op, fmt.Sprintf("不支持的积分操作类型 %d", op.OpType), now)
	}
}

// failPointOpTx 将不可执行的积分操作凭证直接标记为失败并记录原因，防止无效消息反复重试。
func failPointOpTx(ctx context.Context, client *ent.Client, op *ent.UserPointOp, reason string, now time.Time) (ExecuteResult, error) {
	failed, err := client.UserPointOp.UpdateOneID(op.ID).
		SetStatus(sharedmodel.PointOpStatusFailed).
		SetRemark(appendPointFailRemark(op.Remark, reason)).
		SetCompletedAt(now).
		Save(ctx)
	if err != nil {
		return ExecuteResult{}, err
	}
	return ExecuteResult{Op: failed}, nil
}

// executeDeductOpTx 按“先临时积分（expire_at ASC, id ASC）→ 后永久积分”逐桶扣减余额、写 allocations 与当年流水。
func executeDeductOpTx(ctx context.Context, client *ent.Client, sqlDB *stdsql.DB, op *ent.UserPointOp, now time.Time) (ExecuteResult, error) {
	buckets, err := lockAvailableBucketsForDeduct(ctx, client, op.UserID, now)
	if err != nil {
		return ExecuteResult{}, err
	}
	var available int64
	for _, b := range buckets {
		if free := b.BalanceCenti - b.FrozenCenti; free > 0 {
			available += free
		}
	}
	if available < op.PointsCenti {
		failed, saveErr := client.UserPointOp.UpdateOneID(op.ID).
			SetStatus(sharedmodel.PointOpStatusFailed).
			SetRemark(appendPointFailRemark(op.Remark, "可用积分不足")).
			SetCompletedAt(now).
			Save(ctx)
		if saveErr != nil {
			return ExecuteResult{}, saveErr
		}
		return ExecuteResult{Op: failed}, nil
	}

	remaining := op.PointsCenti
	allocs := make([]sharedmodel.PointAllocation, 0, len(buckets))
	logs := NewUserPointLogProvider(client, sqlDB)
	for _, b := range buckets {
		if remaining <= 0 {
			break
		}
		free := b.BalanceCenti - b.FrozenCenti
		if free <= 0 {
			continue
		}
		take := free
		if take > remaining {
			take = remaining
		}
		after := b.BalanceCenti - take
		nextStatus := b.Status
		if after == 0 && b.FrozenCenti == 0 && b.PointType == sharedmodel.PointTypeTemporary && b.BizType != sharedmodel.PointBizActivity {
			nextStatus = sharedmodel.PointBucketStatusExhausted
		}
		if err := client.UserPoint.Update().
			Where(userpoint.UserIDEQ(op.UserID), userpoint.IDEQ(b.ID)).
			SetBalanceCenti(after).
			SetStatus(nextStatus).
			SetUpdatedAt(now).
			Exec(ctx); err != nil {
			return ExecuteResult{}, err
		}
		allocs = append(allocs, sharedmodel.PointAllocation{
			BucketID:    b.ID,
			PointType:   b.PointType,
			BizType:     b.BizType,
			PointsCenti: take,
		})
		if err := logs.Append(ctx, LogCreateInput{
			UserID:                  op.UserID,
			OpID:                    op.ID,
			BucketID:                b.ID,
			PointType:               b.PointType,
			BizType:                 sharedmodel.PointBizConsume,
			Direction:               sharedmodel.PointDirectionOut,
			PointsCenti:             take,
			BucketBalanceAfterCenti: after,
			IdempotencyKey:          op.IdempotencyKey,
			Scene:                   op.Scene,
			Remark:                  op.Remark,
			OperatorType:            op.OperatorType,
			OperatorID:              op.OperatorID,
			CreatedAt:               now,
		}); err != nil {
			return ExecuteResult{}, err
		}
		remaining -= take
	}
	done, err := client.UserPointOp.UpdateOneID(op.ID).
		SetActualCenti(op.PointsCenti).
		SetAllocations(allocs).
		SetStatus(sharedmodel.PointOpStatusSucceeded).
		SetCompletedAt(now).
		Save(ctx)
	if err != nil {
		return ExecuteResult{}, err
	}
	return ExecuteResult{Op: done}, nil
}

// executeRefundOpTx 读取原扣费单 allocations 并按逆序（优先退永久 -> 晚到期临时 -> 早到期临时）精准原路退回原记录，不延长原过期时间。
func executeRefundOpTx(ctx context.Context, client *ent.Client, sqlDB *stdsql.DB, op *ent.UserPointOp, now time.Time) (ExecuteResult, error) {
	orig, err := client.UserPointOp.Query().
		Where(
			userpointop.IdempotencyKeyEQ(op.RefIdempotencyKey),
			predicate.UserPointOp(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return failPointOpTx(ctx, client, op, "原扣费单不存在", now)
		}
		return ExecuteResult{}, err
	}
	refundableBase := orig.ActualCenti
	if refundableBase <= 0 && orig.OpType == sharedmodel.PointOpTypeDeduct {
		refundableBase = orig.PointsCenti
	}
	if (orig.OpType != sharedmodel.PointOpTypeDeduct && orig.OpType != sharedmodel.PointOpTypeSettle) ||
		orig.BizType != sharedmodel.PointBizConsume ||
		orig.Status != sharedmodel.PointOpStatusSucceeded ||
		orig.RefundedCenti+op.PointsCenti > refundableBase {
		return failPointOpTx(ctx, client, op, "原扣费单状态或可退余额校验未通过", now)
	}

	alreadyRefundedByBucket, err := loadPriorRefundedByBucket(ctx, client, orig.IdempotencyKey)
	if err != nil {
		return ExecuteResult{}, err
	}
	remaining := op.PointsCenti
	refundAllocs := make([]sharedmodel.PointAllocation, 0, len(orig.Allocations))
	logs := NewUserPointLogProvider(client, sqlDB)
	// 逆序遍历原 allocations：全额退回 1:1 精确还原；部分退回优先退还永久积分，其次晚到期临时积分。
	for i := len(orig.Allocations) - 1; i >= 0 && remaining > 0; i-- {
		a := orig.Allocations[i]
		availForBucket := a.PointsCenti - alreadyRefundedByBucket[a.BucketID]
		if availForBucket <= 0 {
			continue
		}
		give := availForBucket
		if give > remaining {
			give = remaining
		}
		bucket, getErr := client.UserPoint.Query().
			Where(
				userpoint.UserIDEQ(op.UserID),
				userpoint.IDEQ(a.BucketID),
				predicate.UserPoint(func(s *sql.Selector) { s.ForUpdate() }),
			).
			Only(ctx)
		if getErr != nil {
			return ExecuteResult{}, getErr
		}
		swappedAlloc, swapErr := trySwapRefundToPermanentTx(ctx, client, permSwapRefundInput{
			Logs:           logs,
			RefundOp:       op,
			OrigTempBucket: bucket,
			Give:           give,
			Now:            now,
		})
		if swapErr != nil {
			return ExecuteResult{}, swapErr
		}
		if swappedAlloc.PointsCenti > 0 {
			refundAllocs = append(refundAllocs, swappedAlloc)
			give -= swappedAlloc.PointsCenti
			remaining -= swappedAlloc.PointsCenti
		}
		if give > 0 {
			if err := applyRefundToBucketTx(ctx, client, refundBucketInput{
				Logs:   logs,
				Op:     op,
				Bucket: bucket,
				Give:   give,
				Now:    now,
			}); err != nil {
				return ExecuteResult{}, err
			}
			refundAllocs = append(refundAllocs, sharedmodel.PointAllocation{
				BucketID:    bucket.ID,
				PointType:   bucket.PointType,
				BizType:     bucket.BizType,
				PointsCenti: give,
			})
			remaining -= give
		}
	}
	if remaining > 0 {
		return ExecuteResult{}, fmt.Errorf("refund conservation mismatch: op=%d remaining=%d", op.ID, remaining)
	}
	if _, err := client.UserPointOp.UpdateOneID(orig.ID).
		SetRefundedCenti(orig.RefundedCenti + op.PointsCenti).
		Save(ctx); err != nil {
		return ExecuteResult{}, err
	}
	done, err := client.UserPointOp.UpdateOneID(op.ID).
		SetActualCenti(op.PointsCenti).
		SetAllocations(refundAllocs).
		SetStatus(sharedmodel.PointOpStatusSucceeded).
		SetCompletedAt(now).
		Save(ctx)
	if err != nil {
		return ExecuteResult{}, err
	}
	if err := clawbackOrderRefundShortfallTx(ctx, client, sqlDB, op.UserID, op.PointsCenti, now); err != nil {
		return ExecuteResult{}, err
	}
	return ExecuteResult{Op: done}, nil
}

// executeGrantOpTx 执行队列中的积分发放单（仅活动积分发放时按需加载活动上限配置）。
func executeGrantOpTx(
	ctx context.Context,
	client *ent.Client,
	sqlDB *stdsql.DB,
	op *ent.UserPointOp,
	loadActivitySetting ActivitySettingLoader,
	now time.Time,
) (ExecuteResult, error) {
	var activitySetting sharedmodel.PointsSetting
	if op.BizType == sharedmodel.PointBizActivity && loadActivitySetting != nil {
		loaded, loadErr := loadActivitySetting(ctx)
		if loadErr != nil {
			return ExecuteResult{}, loadErr
		}
		activitySetting = loaded
	}
	var expireAt *time.Time
	if op.PointType == sharedmodel.PointTypeTemporary && op.BizType != sharedmodel.PointBizActivity && op.ExpireDays > 0 {
		t := now.AddDate(0, 0, op.ExpireDays)
		expireAt = &t
	}
	bucketID, actualCenti, err := GrantDirectTx(ctx, client, DirectGrantInput{
		UserID:          op.UserID,
		OpID:            op.ID,
		PointType:       op.PointType,
		BizType:         op.BizType,
		PointsCenti:     op.PointsCenti,
		ExpireAt:        expireAt,
		IdempotencyKey:  op.IdempotencyKey,
		Scene:           op.Scene,
		Remark:          op.Remark,
		OperatorType:    op.OperatorType,
		OperatorID:      op.OperatorID,
		ActivitySetting: activitySetting,
		SQLDB:           sqlDB,
		Now:             now,
	})
	if err != nil {
		return ExecuteResult{}, err
	}
	allocs := []sharedmodel.PointAllocation{}
	if actualCenti > 0 && bucketID > 0 {
		allocs = append(allocs, sharedmodel.PointAllocation{
			BucketID:    bucketID,
			PointType:   op.PointType,
			BizType:     op.BizType,
			PointsCenti: actualCenti,
		})
	}
	done, err := client.UserPointOp.UpdateOneID(op.ID).
		SetActualCenti(actualCenti).
		SetAllocations(allocs).
		SetStatus(sharedmodel.PointOpStatusSucceeded).
		SetCompletedAt(now).
		Save(ctx)
	if err != nil {
		return ExecuteResult{}, err
	}
	return ExecuteResult{Op: done}, nil
}

// lockAvailableBucketsForDeduct 按“先临时（expire_at ASC, id ASC）→ 后永久”锁定当前用户全部可用积分批次。
func lockAvailableBucketsForDeduct(ctx context.Context, client *ent.Client, userID int, now time.Time) ([]*ent.UserPoint, error) {
	tempBuckets, err := client.UserPoint.Query().
		Where(
			userpoint.UserIDEQ(userID),
			userpoint.PointTypeEQ(sharedmodel.PointTypeTemporary),
			userpoint.StatusEQ(sharedmodel.PointBucketStatusActive),
			userpoint.BalanceCentiGT(0),
			userpoint.ExpireAtGT(now),
			predicate.UserPoint(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Order(ent.Asc(userpoint.FieldExpireAt), ent.Asc(userpoint.FieldID)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	permBuckets, err := client.UserPoint.Query().
		Where(
			userpoint.UserIDEQ(userID),
			userpoint.PointTypeEQ(sharedmodel.PointTypePermanent),
			userpoint.StatusEQ(sharedmodel.PointBucketStatusActive),
			userpoint.BalanceCentiGT(0),
			predicate.UserPoint(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Order(ent.Asc(userpoint.FieldID)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	combined := append(tempBuckets, permBuckets...)
	filtered := make([]*ent.UserPoint, 0, len(combined))
	for _, b := range combined {
		if b.BalanceCenti-b.FrozenCenti > 0 {
			filtered = append(filtered, b)
		}
	}
	return filtered, nil
}

// refundBucketInput 封装单桶回退写入与过期归零判断所需参数。
type refundBucketInput struct {
	Logs   *UserPointLogProvider
	Op     *ent.UserPointOp
	Bucket *ent.UserPoint
	Give   int64
	Now    time.Time
}

// applyRefundToBucketTx 将单桶回退额度写入原批次记录与流水：
// 若目标临时/活动桶在退还时刻已过有效期（expire_at <= now），先将桶内原有未清理的自然过期残余独立清零记账，
// 再成对记录“消费回退(+give)+退回即到期失效(-give)”并将桶余额归零，确保每条流水因果与 op_id 100% 干净对齐。
func applyRefundToBucketTx(ctx context.Context, client *ent.Client, input refundBucketInput) error {
	bucket, op, give, now := input.Bucket, input.Op, input.Give, input.Now
	isExpiredTemp := bucket.PointType == sharedmodel.PointTypeTemporary && (bucket.ExpireAt == nil || !bucket.ExpireAt.After(now))
	if !isExpiredTemp {
		afterRefund := bucket.BalanceCenti + give
		if err := client.UserPoint.Update().
			Where(userpoint.UserIDEQ(bucket.UserID), userpoint.IDEQ(bucket.ID)).
			SetBalanceCenti(afterRefund).
			SetStatus(sharedmodel.PointBucketStatusActive).
			SetUpdatedAt(now).
			Exec(ctx); err != nil {
			return err
		}
		return input.Logs.Append(ctx, LogCreateInput{
			UserID:                  op.UserID,
			OpID:                    op.ID,
			BucketID:                bucket.ID,
			PointType:               bucket.PointType,
			BizType:                 sharedmodel.PointBizRefund,
			Direction:               sharedmodel.PointDirectionIn,
			PointsCenti:             give,
			BucketBalanceAfterCenti: afterRefund,
			IdempotencyKey:          op.IdempotencyKey,
			Scene:                   op.Scene,
			Remark:                  op.Remark,
			OperatorType:            op.OperatorType,
			OperatorID:              op.OperatorID,
			CreatedAt:               now,
		})
	}
	freeBefore := bucket.BalanceCenti - bucket.FrozenCenti
	if freeBefore > 0 {
		if err := input.Logs.Append(ctx, LogCreateInput{
			UserID:                  op.UserID,
			BucketID:                bucket.ID,
			PointType:               bucket.PointType,
			BizType:                 sharedmodel.PointBizExpire,
			Direction:               sharedmodel.PointDirectionOut,
			PointsCenti:             freeBefore,
			BucketBalanceAfterCenti: bucket.FrozenCenti,
			Scene:                   "point_expire",
			Remark:                  "临时积分到期自动失效",
			OperatorType:            sharedmodel.PointOperatorScheduler,
			CreatedAt:               now,
		}); err != nil {
			return err
		}
	}
	if err := input.Logs.Append(ctx, LogCreateInput{
		UserID:                  op.UserID,
		OpID:                    op.ID,
		BucketID:                bucket.ID,
		PointType:               bucket.PointType,
		BizType:                 sharedmodel.PointBizRefund,
		Direction:               sharedmodel.PointDirectionIn,
		PointsCenti:             give,
		BucketBalanceAfterCenti: bucket.FrozenCenti + give,
		IdempotencyKey:          op.IdempotencyKey,
		Scene:                   op.Scene,
		Remark:                  op.Remark,
		OperatorType:            op.OperatorType,
		OperatorID:              op.OperatorID,
		CreatedAt:               now,
	}); err != nil {
		return err
	}
	nextStatus := sharedmodel.PointBucketStatusExpired
	if bucket.FrozenCenti > 0 || bucket.BizType == sharedmodel.PointBizActivity {
		nextStatus = sharedmodel.PointBucketStatusActive
	}
	if err := client.UserPoint.Update().
		Where(userpoint.UserIDEQ(bucket.UserID), userpoint.IDEQ(bucket.ID)).
		SetBalanceCenti(bucket.FrozenCenti).
		SetStatus(nextStatus).
		SetUpdatedAt(now).
		Exec(ctx); err != nil {
		return err
	}
	return input.Logs.Append(ctx, LogCreateInput{
		UserID:                  op.UserID,
		OpID:                    op.ID,
		BucketID:                bucket.ID,
		PointType:               bucket.PointType,
		BizType:                 sharedmodel.PointBizExpire,
		Direction:               sharedmodel.PointDirectionOut,
		PointsCenti:             give,
		BucketBalanceAfterCenti: bucket.FrozenCenti,
		IdempotencyKey:          op.IdempotencyKey,
		Scene:                   "refund_expired_bucket",
		Remark:                  "原临时积分批次已过有效期，退回后自动到期失效",
		OperatorType:            sharedmodel.PointOperatorScheduler,
		CreatedAt:               now,
	})
}

// appendPointFailRemark 将异步执行失败原因追加到操作备注中（严格截断至 255 字符以内），便于排障定位。
func appendPointFailRemark(remark, reason string) string {
	note := "[失败: " + reason + "]"
	base := strings.TrimSpace(remark)
	combined := note
	if base != "" {
		combined = base + " " + note
	}
	runes := []rune(combined)
	if len(runes) > 255 {
		return string(runes[:255])
	}
	return combined
}

// loadPriorRefundedByBucket 汇总同一原扣费单此前已成功落账的历次回退在各批次上的累计退还额。
func loadPriorRefundedByBucket(ctx context.Context, client *ent.Client, deductKey string) (map[int]int64, error) {
	items, err := client.UserPointOp.Query().
		Where(
			userpointop.OpTypeEQ(sharedmodel.PointOpTypeRefund),
			userpointop.RefIdempotencyKeyEQ(deductKey),
			userpointop.StatusEQ(sharedmodel.PointOpStatusSucceeded),
		).
		All(ctx)
	if err != nil {
		return nil, err
	}
	result := make(map[int]int64)
	for _, item := range items {
		for _, a := range item.Allocations {
			result[a.BucketID] += a.PointsCenti
		}
	}
	return result, nil
}
