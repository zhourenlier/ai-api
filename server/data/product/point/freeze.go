package point

import (
	"context"
	stdsql "database/sql"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/predicate"
	"project.com/data/product/ent/userpoint"
	"project.com/data/product/ent/userpointop"
	sharedmodel "project.com/model"
)

// FreezeInput 封装两阶段预冻结积分所需参数。
type FreezeInput struct {
	UserID         int
	IdempotencyKey string
	PointsCenti    int64
	Scene          string
	Remark         string
	OperatorType   int
	OperatorID     int
	SQLDB          *stdsql.DB
	Now            time.Time
}

// SettleFreezeInput 封装两阶段预冻结按实消耗确认结算所需参数（PointsCenti 允许为 0 表示零消耗释放）。
type SettleFreezeInput struct {
	UserID               int
	IdempotencyKey       string
	FreezeIdempotencyKey string
	PointsCenti          int64
	Scene                string
	Remark               string
	OperatorType         int
	OperatorID           int
	SQLDB                *stdsql.DB
	Now                  time.Time
}

// UnfreezeInput 封装两阶段预冻结主动取消解冻所需参数。
type UnfreezeInput struct {
	UserID               int
	IdempotencyKey       string
	FreezeIdempotencyKey string
	Remark               string
	OperatorType         int
	OperatorID           int
	SQLDB                *stdsql.DB
	Now                  time.Time
}

// FreezeOpResult 描述预冻结、确认结算或取消解冻完成后的操作凭证与实时余额快照。
type FreezeOpResult struct {
	Op                  *ent.UserPointOp
	Duplicate           bool
	AvailableAfterCenti int64
	FrozenAfterCenti    int64
}

// FreezeTx 在单用户锚点行锁下执行桶级预冻结：按 FEFO 顺序在可用批次上累加 frozen_centi，不扣 balance_centi 且不写消费流水。
func FreezeTx(ctx context.Context, client *ent.Client, input FreezeInput) (FreezeOpResult, error) {
	bucketsProvider := NewUserPointProvider(client, input.SQLDB)
	if err := bucketsProvider.LockUserAnchor(ctx, input.UserID); err != nil {
		return FreezeOpResult{}, err
	}
	ops := NewUserPointOpProvider(client)
	existing, err := ops.GetByIdempotencyKey(ctx, input.IdempotencyKey)
	if err == nil {
		if existing.UserID != input.UserID {
			return FreezeOpResult{}, ErrPointUserMismatch
		}
		if existing.OpType != sharedmodel.PointOpTypeFreeze || existing.PointsCenti != input.PointsCenti {
			return FreezeOpResult{}, ErrPointIdempotencyConflict
		}
		summary, sumErr := bucketsProvider.GetSummary(ctx, input.UserID, input.Now)
		if sumErr != nil {
			return FreezeOpResult{}, sumErr
		}
		return FreezeOpResult{
			Op:                  existing,
			Duplicate:           true,
			AvailableAfterCenti: summary.AvailableCenti,
			FrozenAfterCenti:    summary.FrozenCenti,
		}, nil
	}
	if !ent.IsNotFound(err) {
		return FreezeOpResult{}, err
	}
	summary, err := bucketsProvider.GetSummary(ctx, input.UserID, input.Now)
	if err != nil {
		return FreezeOpResult{}, err
	}
	if summary.AvailableCenti < input.PointsCenti {
		return FreezeOpResult{
			AvailableAfterCenti: summary.AvailableCenti,
			FrozenAfterCenti:    summary.FrozenCenti,
		}, ErrInsufficientPoints
	}

	buckets, err := lockAvailableBucketsForDeduct(ctx, client, input.UserID, input.Now)
	if err != nil {
		return FreezeOpResult{}, err
	}
	remaining := input.PointsCenti
	allocs := make([]sharedmodel.PointAllocation, 0, len(buckets))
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
		if err := client.UserPoint.Update().
			Where(userpoint.UserIDEQ(input.UserID), userpoint.IDEQ(b.ID)).
			SetFrozenCenti(b.FrozenCenti + take).
			SetUpdatedAt(input.Now).
			Exec(ctx); err != nil {
			return FreezeOpResult{}, err
		}
		allocs = append(allocs, sharedmodel.PointAllocation{
			BucketID:    b.ID,
			PointType:   b.PointType,
			BizType:     b.BizType,
			PointsCenti: take,
		})
		remaining -= take
	}
	if remaining > 0 {
		return FreezeOpResult{}, ErrInsufficientPoints
	}

	op, err := client.UserPointOp.Create().
		SetOpNo(generateOpNo(input.Now)).
		SetUserID(input.UserID).
		SetOpType(sharedmodel.PointOpTypeFreeze).
		SetBizType(sharedmodel.PointBizConsume).
		SetIdempotencyKey(strings.TrimSpace(input.IdempotencyKey)).
		SetPointsCenti(input.PointsCenti).
		SetStatus(sharedmodel.PointOpStatusFrozen).
		SetAllocations(allocs).
		SetScene(strings.TrimSpace(input.Scene)).
		SetRemark(strings.TrimSpace(input.Remark)).
		SetOperatorType(normalizeOperatorType(input.OperatorType)).
		SetOperatorID(input.OperatorID).
		SetCreatedAt(input.Now).
		Save(ctx)
	if err != nil {
		return FreezeOpResult{}, err
	}
	return FreezeOpResult{
		Op:                  op,
		Duplicate:           false,
		AvailableAfterCenti: summary.AvailableCenti - input.PointsCenti,
		FrozenAfterCenti:    summary.FrozenCenti + input.PointsCenti,
	}, nil
}

// SettleFreezeTx 在单用户锚点行锁下按实际消耗确认结算预冻结单：
// 正序 FEFO 实扣 actualPoints 并仅对实扣 > 0 写入干净消费流水，未用差额自动解冻（若期间临时桶已过期则归零记到期流水）。
func SettleFreezeTx(ctx context.Context, client *ent.Client, input SettleFreezeInput) (FreezeOpResult, error) {
	bucketsProvider := NewUserPointProvider(client, input.SQLDB)
	if err := bucketsProvider.LockUserAnchor(ctx, input.UserID); err != nil {
		return FreezeOpResult{}, err
	}
	ops := NewUserPointOpProvider(client)
	existing, err := ops.GetByIdempotencyKey(ctx, input.IdempotencyKey)
	if err == nil {
		if existing.UserID != input.UserID {
			return FreezeOpResult{}, ErrPointUserMismatch
		}
		if existing.OpType != sharedmodel.PointOpTypeSettle ||
			existing.RefIdempotencyKey != strings.TrimSpace(input.FreezeIdempotencyKey) ||
			existing.PointsCenti != input.PointsCenti {
			return FreezeOpResult{}, ErrPointIdempotencyConflict
		}
		summary, sumErr := bucketsProvider.GetSummary(ctx, input.UserID, input.Now)
		if sumErr != nil {
			return FreezeOpResult{}, sumErr
		}
		return FreezeOpResult{
			Op:                  existing,
			Duplicate:           true,
			AvailableAfterCenti: summary.AvailableCenti,
			FrozenAfterCenti:    summary.FrozenCenti,
		}, nil
	}
	if !ent.IsNotFound(err) {
		return FreezeOpResult{}, err
	}

	freezeOp, err := lockFreezeOpForUpdate(ctx, client, input.UserID, input.FreezeIdempotencyKey)
	if err != nil {
		return FreezeOpResult{}, err
	}
	if input.PointsCenti < 0 || input.PointsCenti > freezeOp.PointsCenti {
		return FreezeOpResult{}, ErrPointFreezeSettleExceeded
	}
	scene := strings.TrimSpace(input.Scene)
	if scene == "" {
		scene = freezeOp.Scene
	}
	settleOp, err := client.UserPointOp.Create().
		SetOpNo(generateOpNo(input.Now)).
		SetUserID(input.UserID).
		SetOpType(sharedmodel.PointOpTypeSettle).
		SetBizType(sharedmodel.PointBizConsume).
		SetIdempotencyKey(strings.TrimSpace(input.IdempotencyKey)).
		SetRefIdempotencyKey(freezeOp.IdempotencyKey).
		SetPointsCenti(input.PointsCenti).
		SetStatus(sharedmodel.PointOpStatusPending).
		SetAllocations([]sharedmodel.PointAllocation{}).
		SetScene(scene).
		SetRemark(strings.TrimSpace(input.Remark)).
		SetOperatorType(normalizeOperatorType(input.OperatorType)).
		SetOperatorID(input.OperatorID).
		SetCreatedAt(input.Now).
		Save(ctx)
	if err != nil {
		return FreezeOpResult{}, err
	}

	settledAllocs, err := settleFreezeAllocationsTx(ctx, client, settleAllocationsInput{
		SQLDB:        input.SQLDB,
		Op:           settleOp,
		FreezeAllocs: freezeOp.Allocations,
		SettleTarget: input.PointsCenti,
		Now:          input.Now,
	})
	if err != nil {
		return FreezeOpResult{}, err
	}
	doneSettle, err := client.UserPointOp.UpdateOneID(settleOp.ID).
		SetActualCenti(input.PointsCenti).
		SetAllocations(settledAllocs).
		SetStatus(sharedmodel.PointOpStatusSucceeded).
		SetCompletedAt(input.Now).
		Save(ctx)
	if err != nil {
		return FreezeOpResult{}, err
	}
	if _, err := client.UserPointOp.UpdateOneID(freezeOp.ID).
		SetActualCenti(input.PointsCenti).
		SetStatus(sharedmodel.PointOpStatusSucceeded).
		SetCompletedAt(input.Now).
		Save(ctx); err != nil {
		return FreezeOpResult{}, err
	}
	summary, err := bucketsProvider.GetSummary(ctx, input.UserID, input.Now)
	if err != nil {
		return FreezeOpResult{}, err
	}
	return FreezeOpResult{
		Op:                  doneSettle,
		Duplicate:           false,
		AvailableAfterCenti: summary.AvailableCenti,
		FrozenAfterCenti:    summary.FrozenCenti,
	}, nil
}

// UnfreezeTx 在单用户锚点行锁下全额取消解冻预冻结单（零消费流水污染，期间已过期临时桶释放后同步记到期失效）。
func UnfreezeTx(ctx context.Context, client *ent.Client, input UnfreezeInput) (FreezeOpResult, error) {
	bucketsProvider := NewUserPointProvider(client, input.SQLDB)
	if err := bucketsProvider.LockUserAnchor(ctx, input.UserID); err != nil {
		return FreezeOpResult{}, err
	}
	ops := NewUserPointOpProvider(client)
	existing, err := ops.GetByIdempotencyKey(ctx, input.IdempotencyKey)
	if err == nil {
		if existing.UserID != input.UserID {
			return FreezeOpResult{}, ErrPointUserMismatch
		}
		if existing.OpType != sharedmodel.PointOpTypeUnfreeze ||
			existing.RefIdempotencyKey != strings.TrimSpace(input.FreezeIdempotencyKey) {
			return FreezeOpResult{}, ErrPointIdempotencyConflict
		}
		summary, sumErr := bucketsProvider.GetSummary(ctx, input.UserID, input.Now)
		if sumErr != nil {
			return FreezeOpResult{}, sumErr
		}
		return FreezeOpResult{
			Op:                  existing,
			Duplicate:           true,
			AvailableAfterCenti: summary.AvailableCenti,
			FrozenAfterCenti:    summary.FrozenCenti,
		}, nil
	}
	if !ent.IsNotFound(err) {
		return FreezeOpResult{}, err
	}

	freezeOp, err := lockFreezeOpForUpdate(ctx, client, input.UserID, input.FreezeIdempotencyKey)
	if err != nil {
		return FreezeOpResult{}, err
	}
	unfreezeOp, err := client.UserPointOp.Create().
		SetOpNo(generateOpNo(input.Now)).
		SetUserID(input.UserID).
		SetOpType(sharedmodel.PointOpTypeUnfreeze).
		SetBizType(sharedmodel.PointBizConsume).
		SetIdempotencyKey(strings.TrimSpace(input.IdempotencyKey)).
		SetRefIdempotencyKey(freezeOp.IdempotencyKey).
		SetPointsCenti(freezeOp.PointsCenti).
		SetActualCenti(freezeOp.PointsCenti).
		SetStatus(sharedmodel.PointOpStatusSucceeded).
		SetAllocations(freezeOp.Allocations).
		SetScene(freezeOp.Scene).
		SetRemark(strings.TrimSpace(input.Remark)).
		SetOperatorType(normalizeOperatorType(input.OperatorType)).
		SetOperatorID(input.OperatorID).
		SetCreatedAt(input.Now).
		SetCompletedAt(input.Now).
		Save(ctx)
	if err != nil {
		return FreezeOpResult{}, err
	}
	if _, err := settleFreezeAllocationsTx(ctx, client, settleAllocationsInput{
		SQLDB:        input.SQLDB,
		Op:           unfreezeOp,
		FreezeAllocs: freezeOp.Allocations,
		SettleTarget: 0,
		Now:          input.Now,
	}); err != nil {
		return FreezeOpResult{}, err
	}
	if _, err := client.UserPointOp.UpdateOneID(freezeOp.ID).
		SetActualCenti(0).
		SetStatus(sharedmodel.PointOpStatusCancelled).
		SetRemark(appendPointFailRemark(freezeOp.Remark, strings.TrimSpace(input.Remark))).
		SetCompletedAt(input.Now).
		Save(ctx); err != nil {
		return FreezeOpResult{}, err
	}
	summary, err := bucketsProvider.GetSummary(ctx, input.UserID, input.Now)
	if err != nil {
		return FreezeOpResult{}, err
	}
	return FreezeOpResult{
		Op:                  unfreezeOp,
		Duplicate:           false,
		AvailableAfterCenti: summary.AvailableCenti,
		FrozenAfterCenti:    summary.FrozenCenti,
	}, nil
}

// ReleaseExpiredFreezesBatch 分批自动解冻超过超时阈值仍处于 Frozen 状态的僵尸预冻结单，返回释放条数与受影响用户 ID 列表。
func ReleaseExpiredFreezesBatch(
	ctx context.Context,
	client *ent.Client,
	sqlDB *stdsql.DB,
	cutoff, now time.Time,
	limit int,
) (int64, []int, error) {
	if limit <= 0 {
		limit = 200
	}
	expiredOps, err := client.UserPointOp.Query().
		Where(
			userpointop.OpTypeEQ(sharedmodel.PointOpTypeFreeze),
			userpointop.StatusEQ(sharedmodel.PointOpStatusFrozen),
			userpointop.CreatedAtLTE(cutoff),
			predicate.UserPointOp(func(s *sql.Selector) { s.ForUpdate(sql.WithLockAction(sql.SkipLocked)) }),
		).
		Order(ent.Asc(userpointop.FieldCreatedAt), ent.Asc(userpointop.FieldID)).
		Limit(limit).
		All(ctx)
	if err != nil || len(expiredOps) == 0 {
		return 0, nil, err
	}
	var count int64
	seen := make(map[int]struct{}, len(expiredOps))
	users := make([]int, 0, len(expiredOps))
	for _, freezeOp := range expiredOps {
		if err := NewUserPointProvider(client, sqlDB).LockUserAnchor(ctx, freezeOp.UserID); err != nil {
			return count, users, err
		}
		if _, err := settleFreezeAllocationsTx(ctx, client, settleAllocationsInput{
			SQLDB:        sqlDB,
			Op:           freezeOp,
			FreezeAllocs: freezeOp.Allocations,
			SettleTarget: 0,
			Now:          now,
		}); err != nil {
			return count, users, err
		}
		if _, err := client.UserPointOp.UpdateOneID(freezeOp.ID).
			SetActualCenti(0).
			SetStatus(sharedmodel.PointOpStatusCancelled).
			SetRemark(appendPointFailRemark(freezeOp.Remark, "冻结超时自动解冻")).
			SetCompletedAt(now).
			Save(ctx); err != nil {
			return count, users, err
		}
		if _, ok := seen[freezeOp.UserID]; !ok {
			seen[freezeOp.UserID] = struct{}{}
			users = append(users, freezeOp.UserID)
		}
		count++
	}
	return count, users, nil
}

// lockFreezeOpForUpdate 锁定并校验待结算/解冻的目标预冻结单（归属当前用户且处于 Frozen 态）。
func lockFreezeOpForUpdate(ctx context.Context, client *ent.Client, userID int, freezeKey string) (*ent.UserPointOp, error) {
	op, err := client.UserPointOp.Query().
		Where(
			userpointop.IdempotencyKeyEQ(strings.TrimSpace(freezeKey)),
			predicate.UserPointOp(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, ErrPointOpNotFound
		}
		return nil, err
	}
	if op.UserID != userID {
		return nil, ErrPointUserMismatch
	}
	if op.OpType != sharedmodel.PointOpTypeFreeze || op.Status != sharedmodel.PointOpStatusFrozen {
		return nil, ErrPointFreezeNotActive
	}
	return op, nil
}

// settleAllocationsInput 封装遍历预冻结拆桶明细执行实扣与释放所需参数。
type settleAllocationsInput struct {
	SQLDB        *stdsql.DB
	Op           *ent.UserPointOp
	FreezeAllocs []sharedmodel.PointAllocation
	SettleTarget int64
	Now          time.Time
}

// freezeBucketSettleInput 封装单桶预冻结实扣、解冻与过期释放归零所需参数。
type freezeBucketSettleInput struct {
	Logs        *UserPointLogProvider
	Op          *ent.UserPointOp
	Bucket      *ent.UserPoint
	AllocTotal  int64
	SettleTake  int64
	ReleaseTake int64
	Now         time.Time
}

// settleFreezeAllocationsTx 遍历原预冻结拆桶明细，正序实扣 settleTarget 并释放剩余冻结额（过期临时桶释放部分自动归零记流水）。
func settleFreezeAllocationsTx(ctx context.Context, client *ent.Client, input settleAllocationsInput) ([]sharedmodel.PointAllocation, error) {
	remaining := input.SettleTarget
	settled := make([]sharedmodel.PointAllocation, 0, len(input.FreezeAllocs))
	logs := NewUserPointLogProvider(client, input.SQLDB)
	for _, a := range input.FreezeAllocs {
		settleTake := a.PointsCenti
		if settleTake > remaining {
			settleTake = remaining
		}
		releaseTake := a.PointsCenti - settleTake
		bucket, err := client.UserPoint.Query().
			Where(
				userpoint.UserIDEQ(input.Op.UserID),
				userpoint.IDEQ(a.BucketID),
				predicate.UserPoint(func(s *sql.Selector) { s.ForUpdate() }),
			).
			Only(ctx)
		if err != nil {
			return nil, err
		}
		if err := applyFreezeBucketSettlementTx(ctx, client, freezeBucketSettleInput{
			Logs:        logs,
			Op:          input.Op,
			Bucket:      bucket,
			AllocTotal:  a.PointsCenti,
			SettleTake:  settleTake,
			ReleaseTake: releaseTake,
			Now:         input.Now,
		}); err != nil {
			return nil, err
		}
		if settleTake > 0 {
			settled = append(settled, sharedmodel.PointAllocation{
				BucketID:    bucket.ID,
				PointType:   bucket.PointType,
				BizType:     bucket.BizType,
				PointsCenti: settleTake,
			})
			remaining -= settleTake
		}
	}
	return settled, nil
}

// applyFreezeBucketSettlementTx 在单桶上原子完成实扣、解冻及过期释放归零（保证 frozen_centi <= balance_centi 不变式）。
func applyFreezeBucketSettlementTx(ctx context.Context, client *ent.Client, input freezeBucketSettleInput) error {
	bucket, op, now := input.Bucket, input.Op, input.Now
	newFrozen := bucket.FrozenCenti - input.AllocTotal
	if newFrozen < 0 {
		newFrozen = 0
	}
	afterSettle := bucket.BalanceCenti - input.SettleTake
	if afterSettle < 0 {
		afterSettle = 0
	}
	if input.SettleTake > 0 {
		if err := input.Logs.Append(ctx, LogCreateInput{
			UserID:                  op.UserID,
			OpID:                    op.ID,
			BucketID:                bucket.ID,
			PointType:               bucket.PointType,
			BizType:                 sharedmodel.PointBizConsume,
			Direction:               sharedmodel.PointDirectionOut,
			PointsCenti:             input.SettleTake,
			BucketBalanceAfterCenti: afterSettle,
			IdempotencyKey:          op.IdempotencyKey,
			Scene:                   op.Scene,
			Remark:                  op.Remark,
			OperatorType:            op.OperatorType,
			OperatorID:              op.OperatorID,
			CreatedAt:               now,
		}); err != nil {
			return err
		}
	}
	finalBalance := afterSettle
	isExpiredTemp := bucket.PointType == sharedmodel.PointTypeTemporary && (bucket.ExpireAt == nil || !bucket.ExpireAt.After(now))
	if input.ReleaseTake > 0 && isExpiredTemp {
		expireTake := input.ReleaseTake
		if expireTake > finalBalance-newFrozen {
			expireTake = finalBalance - newFrozen
		}
		if expireTake > 0 {
			finalBalance -= expireTake
			if err := input.Logs.Append(ctx, LogCreateInput{
				UserID:                  op.UserID,
				OpID:                    op.ID,
				BucketID:                bucket.ID,
				PointType:               bucket.PointType,
				BizType:                 sharedmodel.PointBizExpire,
				Direction:               sharedmodel.PointDirectionOut,
				PointsCenti:             expireTake,
				BucketBalanceAfterCenti: finalBalance,
				IdempotencyKey:          op.IdempotencyKey,
				Scene:                   "freeze_release_expired",
				Remark:                  "冻结期间临时积分已过期，释放后自动失效",
				OperatorType:            sharedmodel.PointOperatorScheduler,
				CreatedAt:               now,
			}); err != nil {
				return err
			}
		}
	}
	nextStatus := bucket.Status
	if finalBalance == 0 && newFrozen == 0 && bucket.PointType == sharedmodel.PointTypeTemporary && bucket.BizType != sharedmodel.PointBizActivity {
		if isExpiredTemp {
			nextStatus = sharedmodel.PointBucketStatusExpired
		} else {
			nextStatus = sharedmodel.PointBucketStatusExhausted
		}
	}
	return client.UserPoint.Update().
		Where(userpoint.UserIDEQ(bucket.UserID), userpoint.IDEQ(bucket.ID)).
		SetBalanceCenti(finalBalance).
		SetFrozenCenti(newFrozen).
		SetStatus(nextStatus).
		SetUpdatedAt(now).
		Exec(ctx)
}
