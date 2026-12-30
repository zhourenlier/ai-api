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

// RevokeByOrderRefundTx 在订单退款事务中严格按该订单实际发分凭证（user_point_ops）幂等回收积分：
// 若订单尚未实际发分则仅落占位凭证不误扣用户自有积分；若已发分则剔除自然过期未用额后优先从原入账 BucketID 精准扣回。
func RevokeByOrderRefundTx(ctx context.Context, client *ent.Client, input OrderRefundRevokeInput) (int64, error) {
	orderNo := strings.TrimSpace(input.OrderNo)
	if orderNo == "" {
		return 0, nil
	}
	if err := NewUserPointProvider(client).LockUserAnchor(ctx, input.UserID); err != nil {
		return 0, err
	}
	idemKey := "order_refund:" + orderNo
	if _, err := NewUserPointOpProvider(client).GetByIdempotencyKey(ctx, idemKey); err == nil {
		return 0, nil
	} else if !ent.IsNotFound(err) {
		return 0, err
	}
	actualGranted, grantedPermCenti, grantedBucketIDs, err := loadActualOrderGrantSummary(ctx, client, orderNo)
	if err != nil {
		return 0, err
	}
	if actualGranted <= 0 {
		return 0, recordOrderRefundNoopOpTx(ctx, client, input, orderNo, idemKey)
	}
	logs := NewUserPointLogProvider(client, input.SQLDB)
	expiredUnused, err := reconcileExpiredOrderTempBucketsTx(ctx, client, logs, input.UserID, grantedBucketIDs, input.Now)
	if err != nil {
		return 0, err
	}
	effectiveTarget := actualGranted - expiredUnused
	if effectiveTarget <= 0 {
		return 0, recordOrderRefundNoopOpTx(ctx, client, input, orderNo, idemKey)
	}

	op, opErr := client.UserPointOp.Create().
		SetOpNo(generateOpNo(input.Now)).
		SetUserID(input.UserID).
		SetOpType(sharedmodel.PointOpTypeDeduct).
		SetBizType(sharedmodel.PointBizOrderRefund).
		SetIdempotencyKey(idemKey).
		SetPointsCenti(effectiveTarget).
		SetStatus(sharedmodel.PointOpStatusPending).
		SetAllocations([]sharedmodel.PointAllocation{}).
		SetScene("order_refund").
		SetRemark("订单退款回收积分: " + orderNo).
		SetOperatorType(sharedmodel.PointOperatorAdmin).
		SetOperatorID(input.OperatorAdminID).
		SetCreatedAt(input.Now).
		Save(ctx)
	if opErr != nil {
		return 0, opErr
	}

	buckets, err := lockAvailableBucketsForDeduct(ctx, client, input.UserID, input.Now)
	if err != nil {
		return 0, err
	}
	ordered := orderBucketsByGrantFirst(buckets, grantedBucketIDs, input.OriginPointType, orderNo)
	revoked, revokedFromPerm, allocs, err := deductOrderRefundBucketsTx(ctx, client, orderRefundDeductInput{
		Logs:            logs,
		Op:              op,
		Buckets:         ordered,
		TargetCenti:     effectiveTarget,
		OrderNo:         orderNo,
		IdempotencyKey:  idemKey,
		OperatorAdminID: input.OperatorAdminID,
		Now:             input.Now,
	})
	if err != nil {
		return revoked, err
	}
	crossPermCenti := revokedFromPerm - grantedPermCenti
	if crossPermCenti < 0 {
		crossPermCenti = 0
	}
	if _, updErr := client.UserPointOp.UpdateOneID(op.ID).
		SetActualCenti(revoked).
		SetSwapPermPendingCenti(crossPermCenti).
		SetAllocations(allocs).
		SetStatus(sharedmodel.PointOpStatusSucceeded).
		SetCompletedAt(input.Now).
		Save(ctx); updErr != nil {
		return revoked, updErr
	}
	return revoked, nil
}

// orderRefundDeductInput 封装订单退款逐桶扣回所需参数。
type orderRefundDeductInput struct {
	Logs            *UserPointLogProvider
	Op              *ent.UserPointOp
	Buckets         []*ent.UserPoint
	TargetCenti     int64
	OrderNo         string
	IdempotencyKey  string
	OperatorAdminID int
	Now             time.Time
}

// deductOrderRefundBucketsTx 按排定优先级逐桶扣回订单退款积分，返回实际回收总额、永久桶扣回额及拆桶快照。
func deductOrderRefundBucketsTx(ctx context.Context, client *ent.Client, in orderRefundDeductInput) (int64, int64, []sharedmodel.PointAllocation, error) {
	remaining := in.TargetCenti
	var revoked, revokedFromPerm int64
	allocs := make([]sharedmodel.PointAllocation, 0, len(in.Buckets))
	for _, b := range in.Buckets {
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
			Where(userpoint.UserIDEQ(in.Op.UserID), userpoint.IDEQ(b.ID)).
			SetBalanceCenti(after).
			SetStatus(nextStatus).
			SetUpdatedAt(in.Now).
			Exec(ctx); err != nil {
			return revoked, revokedFromPerm, allocs, err
		}
		allocs = append(allocs, sharedmodel.PointAllocation{
			BucketID:    b.ID,
			PointType:   b.PointType,
			BizType:     b.BizType,
			PointsCenti: take,
		})
		if b.PointType == sharedmodel.PointTypePermanent {
			revokedFromPerm += take
		}
		if err := in.Logs.Append(ctx, LogCreateInput{
			UserID:                  in.Op.UserID,
			OpID:                    in.Op.ID,
			BucketID:                b.ID,
			PointType:               b.PointType,
			BizType:                 sharedmodel.PointBizOrderRefund,
			Direction:               sharedmodel.PointDirectionOut,
			PointsCenti:             take,
			BucketBalanceAfterCenti: after,
			IdempotencyKey:          in.IdempotencyKey,
			Scene:                   "order_refund",
			Remark:                  "订单退款回收积分: " + in.OrderNo,
			OperatorType:            sharedmodel.PointOperatorAdmin,
			OperatorID:              in.OperatorAdminID,
			CreatedAt:               in.Now,
		}); err != nil {
			return revoked, revokedFromPerm, allocs, err
		}
		remaining -= take
		revoked += take
	}
	return revoked, revokedFromPerm, allocs, nil
}

// recordOrderRefundNoopOpTx 为尚未实际发分或未用额度已全部自然过期的退款订单写入免扣占位凭证，防迟到支付消息补发。
func recordOrderRefundNoopOpTx(ctx context.Context, client *ent.Client, input OrderRefundRevokeInput, orderNo, idemKey string) error {
	sentinelPoints := input.TargetCenti
	if sentinelPoints <= 0 {
		sentinelPoints = 1
	}
	_, err := client.UserPointOp.Create().
		SetOpNo(generateOpNo(input.Now)).
		SetUserID(input.UserID).
		SetOpType(sharedmodel.PointOpTypeDeduct).
		SetBizType(sharedmodel.PointBizOrderRefund).
		SetIdempotencyKey(idemKey).
		SetPointsCenti(sentinelPoints).
		SetActualCenti(0).
		SetStatus(sharedmodel.PointOpStatusSucceeded).
		SetAllocations([]sharedmodel.PointAllocation{}).
		SetScene("order_refund").
		SetRemark("订单退款回收积分(免扣占位): " + orderNo).
		SetOperatorType(sharedmodel.PointOperatorAdmin).
		SetOperatorID(input.OperatorAdminID).
		SetCreatedAt(input.Now).
		SetCompletedAt(input.Now).
		Save(ctx)
	return err
}

// reconcileExpiredOrderTempBucketsTx 核算原订单专属临时桶已自然过期未消费的积分额并从待回收额中剔除，防跨期双重扣减。
func reconcileExpiredOrderTempBucketsTx(
	ctx context.Context,
	client *ent.Client,
	logs *UserPointLogProvider,
	userID int,
	grantedBucketIDs map[int]bool,
	now time.Time,
) (int64, error) {
	if len(grantedBucketIDs) == 0 {
		return 0, nil
	}
	ids := make([]int, 0, len(grantedBucketIDs))
	for id := range grantedBucketIDs {
		ids = append(ids, id)
	}
	buckets, err := client.UserPoint.Query().
		Where(
			userpoint.UserIDEQ(userID),
			userpoint.IDIn(ids...),
			predicate.UserPoint(func(s *sql.Selector) { s.ForUpdate() }),
		).
		All(ctx)
	if err != nil {
		return 0, err
	}
	var expiredTotal int64
	for _, b := range buckets {
		if b.PointType != sharedmodel.PointTypeTemporary || b.BizType == sharedmodel.PointBizActivity {
			continue
		}
		if b.ExpireAt == nil || b.ExpireAt.After(now) {
			continue
		}
		unused := b.BalanceCenti - b.FrozenCenti
		if unused > 0 {
			nextStatus := sharedmodel.PointBucketStatusExpired
			if b.FrozenCenti > 0 {
				nextStatus = sharedmodel.PointBucketStatusActive
			}
			if updErr := client.UserPoint.Update().
				Where(userpoint.UserIDEQ(b.UserID), userpoint.IDEQ(b.ID)).
				SetBalanceCenti(b.FrozenCenti).
				SetStatus(nextStatus).
				SetUpdatedAt(now).
				Exec(ctx); updErr != nil {
				return 0, updErr
			}
			if logErr := logs.Append(ctx, LogCreateInput{
				UserID:                  b.UserID,
				BucketID:                b.ID,
				PointType:               b.PointType,
				BizType:                 sharedmodel.PointBizExpire,
				Direction:               sharedmodel.PointDirectionOut,
				PointsCenti:             unused,
				BucketBalanceAfterCenti: b.FrozenCenti,
				Scene:                   "point_expire",
				Remark:                  "临时积分到期自动失效",
				OperatorType:            sharedmodel.PointOperatorScheduler,
				CreatedAt:               now,
			}); logErr != nil {
				return 0, logErr
			}
		}
		bucketExpired, sumErr := logs.SumBucketExpiredCenti(ctx, b.UserID, b.ID, b.CreatedAt, now)
		if sumErr != nil {
			return 0, sumErr
		}
		expiredTotal += bucketExpired
	}
	return expiredTotal, nil
}

// loadActualOrderGrantSummary 查询指定订单实际成功入账的积分总额、永久积分总额及精确入账批次 ID 集合。
func loadActualOrderGrantSummary(ctx context.Context, client *ent.Client, orderNo string) (int64, int64, map[int]bool, error) {
	ops, err := client.UserPointOp.Query().
		Where(
			userpointop.OpTypeEQ(sharedmodel.PointOpTypeGrant),
			userpointop.StatusEQ(sharedmodel.PointOpStatusSucceeded),
			userpointop.IdempotencyKeyIn("order_paid:"+orderNo, "order_bonus:"+orderNo),
		).
		All(ctx)
	if err != nil {
		return 0, 0, nil, err
	}
	var total int64
	var permTotal int64
	bucketIDs := make(map[int]bool, len(ops))
	for _, item := range ops {
		total += item.ActualCenti
		for _, a := range item.Allocations {
			if a.BucketID > 0 {
				bucketIDs[a.BucketID] = true
			}
			if a.PointType == sharedmodel.PointTypePermanent {
				permTotal += a.PointsCenti
			}
		}
	}
	return total, permTotal, bucketIDs, nil
}

// orderBucketsByGrantFirst 优先按原订单发分凭证记录的精确 BucketID 扣回（本单临时桶优先于本单永久桶），其次按常规 FEFO 顺序补扣。
func orderBucketsByGrantFirst(buckets []*ent.UserPoint, grantedBucketIDs map[int]bool, originPointType int, orderNo string) []*ent.UserPoint {
	preferredTemp := make([]*ent.UserPoint, 0, len(buckets))
	preferredPerm := make([]*ent.UserPoint, 0, len(buckets))
	others := make([]*ent.UserPoint, 0, len(buckets))
	isPreferred := func(b *ent.UserPoint) bool {
		if len(grantedBucketIDs) > 0 {
			return grantedBucketIDs[b.ID]
		}
		if originPointType == sharedmodel.PointTypePermanent {
			return b.PointType == sharedmodel.PointTypePermanent
		}
		return b.SourceRef == orderNo
	}
	for _, b := range buckets {
		if !isPreferred(b) {
			others = append(others, b)
			continue
		}
		if b.PointType == sharedmodel.PointTypeTemporary {
			preferredTemp = append(preferredTemp, b)
		} else {
			preferredPerm = append(preferredPerm, b)
		}
	}
	ordered := make([]*ent.UserPoint, 0, len(buckets))
	ordered = append(ordered, preferredTemp...)
	ordered = append(ordered, preferredPerm...)
	ordered = append(ordered, others...)
	return ordered
}

// permSwapRefundInput 封装跨桶垫扣永久积分置换归还所需参数。
type permSwapRefundInput struct {
	Logs           *UserPointLogProvider
	RefundOp       *ent.UserPointOp
	OrigTempBucket *ent.UserPoint
	Give           int64
	Now            time.Time
}

// trySwapRefundToPermanentTx 当消费回退目标桶属于已退款订单的临时桶、且该订单退款曾跨桶垫扣过用户自有永久积分时，
// 在 swap_perm_pending_centi 额度内直接置换归还到用户唯一永久积分桶，避免自有永久积分降级或因原临时桶过期而灭失。
func trySwapRefundToPermanentTx(ctx context.Context, client *ent.Client, input permSwapRefundInput) (sharedmodel.PointAllocation, error) {
	origTempBucket, refundOp, give, now := input.OrigTempBucket, input.RefundOp, input.Give, input.Now
	orderNo := strings.TrimSpace(origTempBucket.SourceRef)
	if give <= 0 || origTempBucket.PointType != sharedmodel.PointTypeTemporary || orderNo == "" {
		return sharedmodel.PointAllocation{}, nil
	}
	orderRefundOp, err := client.UserPointOp.Query().
		Where(
			userpointop.IdempotencyKeyEQ("order_refund:"+orderNo),
			userpointop.UserIDEQ(refundOp.UserID),
			userpointop.SwapPermPendingCentiGT(0),
			predicate.UserPointOp(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return sharedmodel.PointAllocation{}, nil
		}
		return sharedmodel.PointAllocation{}, err
	}
	swapCenti := give
	if swapCenti > orderRefundOp.SwapPermPendingCenti {
		swapCenti = orderRefundOp.SwapPermPendingCenti
	}
	permBucket, permAfter, err := creditPermanentBucketForSwapTx(ctx, client, refundOp.UserID, swapCenti, now)
	if err != nil {
		return sharedmodel.PointAllocation{}, err
	}
	if _, err := client.UserPointOp.UpdateOneID(orderRefundOp.ID).
		SetSwapPermPendingCenti(orderRefundOp.SwapPermPendingCenti - swapCenti).
		Save(ctx); err != nil {
		return sharedmodel.PointAllocation{}, err
	}
	if err := input.Logs.Append(ctx, LogCreateInput{
		UserID:                  refundOp.UserID,
		OpID:                    refundOp.ID,
		BucketID:                permBucket.ID,
		PointType:               sharedmodel.PointTypePermanent,
		BizType:                 sharedmodel.PointBizRefund,
		Direction:               sharedmodel.PointDirectionIn,
		PointsCenti:             swapCenti,
		BucketBalanceAfterCenti: permAfter,
		IdempotencyKey:          refundOp.IdempotencyKey,
		Scene:                   "order_refund_perm_swap",
		Remark:                  "原订单已退款跨桶垫扣永久积分置换归还: " + orderNo,
		OperatorType:            refundOp.OperatorType,
		OperatorID:              refundOp.OperatorID,
		CreatedAt:               now,
	}); err != nil {
		return sharedmodel.PointAllocation{}, err
	}
	return sharedmodel.PointAllocation{
		BucketID:    permBucket.ID,
		PointType:   sharedmodel.PointTypePermanent,
		BizType:     permBucket.BizType,
		PointsCenti: swapCenti,
	}, nil
}

// creditPermanentBucketForSwapTx 为永久积分置换归还原子增加用户唯一永久桶余额并返回更新后余额。
func creditPermanentBucketForSwapTx(ctx context.Context, client *ent.Client, userID int, addCenti int64, now time.Time) (*ent.UserPoint, int64, error) {
	bucket, err := client.UserPoint.Query().
		Where(
			userpoint.UserIDEQ(userID),
			userpoint.PointTypeEQ(sharedmodel.PointTypePermanent),
			predicate.UserPoint(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
	if err != nil {
		if !ent.IsNotFound(err) {
			return nil, 0, err
		}
		created, createErr := client.UserPoint.Create().
			SetUserID(userID).
			SetPointType(sharedmodel.PointTypePermanent).
			SetBizType(sharedmodel.PointBizSystemGrant).
			SetTotalCenti(addCenti).
			SetBalanceCenti(addCenti).
			SetStatus(sharedmodel.PointBucketStatusActive).
			SetRemark("用户永久积分主账户").
			SetCreatedAt(now).
			SetUpdatedAt(now).
			Save(ctx)
		if createErr != nil {
			return nil, 0, createErr
		}
		return created, addCenti, nil
	}
	after := bucket.BalanceCenti + addCenti
	if err := client.UserPoint.Update().
		Where(userpoint.UserIDEQ(userID), userpoint.IDEQ(bucket.ID)).
		SetBalanceCenti(after).
		SetStatus(sharedmodel.PointBucketStatusActive).
		SetUpdatedAt(now).
		Exec(ctx); err != nil {
		return nil, 0, err
	}
	return bucket, after, nil
}

// clawbackOrderRefundShortfallTx 在消费扣费原路回退入账后，同事务检查该用户是否存在历史订单退款未足额扣回的欠额；
// 若存在则在本次回退释放的可用额度内自动补扣冲抵并更新原退单凭证，彻底堵死“先消费锁分→订单退钱→取消消费退分”套利闭环。
func clawbackOrderRefundShortfallTx(ctx context.Context, client *ent.Client, sqlDB *stdsql.DB, userID int, maxClawbackCenti int64, now time.Time) error {
	if maxClawbackCenti <= 0 {
		return nil
	}
	refundOps, err := client.UserPointOp.Query().
		Where(
			userpointop.UserIDEQ(userID),
			userpointop.OpTypeEQ(sharedmodel.PointOpTypeDeduct),
			userpointop.BizTypeEQ(sharedmodel.PointBizOrderRefund),
			userpointop.StatusEQ(sharedmodel.PointOpStatusSucceeded),
			predicate.UserPointOp(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Order(ent.Asc(userpointop.FieldID)).
		All(ctx)
	if err != nil {
		return err
	}
	var pendingOps []*ent.UserPointOp
	for _, item := range refundOps {
		if item.ActualCenti < item.PointsCenti {
			pendingOps = append(pendingOps, item)
		}
	}
	if len(pendingOps) == 0 {
		return nil
	}
	budget := maxClawbackCenti
	for _, orderOp := range pendingOps {
		if budget <= 0 {
			break
		}
		want := orderOp.PointsCenti - orderOp.ActualCenti
		if want > budget {
			want = budget
		}
		collected, err := applySingleOrderShortfallClawbackTx(ctx, client, sqlDB, orderOp, want, now)
		if err != nil {
			return err
		}
		budget -= collected
	}
	return nil
}

// applySingleOrderShortfallClawbackTx 针对单笔存在欠额的订单退款凭证，从当前可用桶中补扣最多 want 额度并更新凭证与流水。
func applySingleOrderShortfallClawbackTx(
	ctx context.Context,
	client *ent.Client,
	sqlDB *stdsql.DB,
	orderOp *ent.UserPointOp,
	want int64,
	now time.Time,
) (int64, error) {
	buckets, err := lockAvailableBucketsForDeduct(ctx, client, orderOp.UserID, now)
	if err != nil || len(buckets) == 0 {
		return 0, err
	}
	orderNo := strings.TrimPrefix(orderOp.IdempotencyKey, "order_refund:")
	ordered := orderBucketsByGrantFirst(buckets, nil, 0, orderNo)
	remaining := want
	var collected int64
	allocs := append([]sharedmodel.PointAllocation{}, orderOp.Allocations...)
	logs := NewUserPointLogProvider(client, sqlDB)
	for _, b := range ordered {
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
			Where(userpoint.UserIDEQ(orderOp.UserID), userpoint.IDEQ(b.ID)).
			SetBalanceCenti(after).
			SetStatus(nextStatus).
			SetUpdatedAt(now).
			Exec(ctx); err != nil {
			return collected, err
		}
		allocs = append(allocs, sharedmodel.PointAllocation{
			BucketID:    b.ID,
			PointType:   b.PointType,
			BizType:     b.BizType,
			PointsCenti: take,
		})
		if err := logs.Append(ctx, LogCreateInput{
			UserID:                  orderOp.UserID,
			OpID:                    orderOp.ID,
			BucketID:                b.ID,
			PointType:               b.PointType,
			BizType:                 sharedmodel.PointBizOrderRefund,
			Direction:               sharedmodel.PointDirectionOut,
			PointsCenti:             take,
			BucketBalanceAfterCenti: after,
			IdempotencyKey:          orderOp.IdempotencyKey,
			Scene:                   "order_refund_clawback",
			Remark:                  "消费回退自动冲抵订单退款欠额: " + orderNo,
			OperatorType:            orderOp.OperatorType,
			OperatorID:              orderOp.OperatorID,
			CreatedAt:               now,
		}); err != nil {
			return collected, err
		}
		remaining -= take
		collected += take
	}
	if collected > 0 {
		if _, err := client.UserPointOp.UpdateOneID(orderOp.ID).
			SetActualCenti(orderOp.ActualCenti + collected).
			SetAllocations(allocs).
			Save(ctx); err != nil {
			return collected, err
		}
	}
	return collected, nil
}
