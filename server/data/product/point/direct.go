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
	sharedmodel "project.com/model"
)

// DirectGrantInput 封装订单支付履约或管理员直接入账积分所需的参数（均采用 centi 定点整数）。
type DirectGrantInput struct {
	UserID               int
	OpID                 int
	PointType            int
	BizType              int
	PointsCenti          int64
	ExpireAt             *time.Time
	SourceRef            string
	IdempotencyKey       string
	EnforceOpIdempotency bool
	Scene                string
	Remark               string
	OperatorType         int
	OperatorID           int
	ActivitySetting      sharedmodel.PointsSetting
	SQLDB                *stdsql.DB
	Now                  time.Time
}

// OrderRefundRevokeInput 封装订单退款事务回收对应积分所需的参数。
type OrderRefundRevokeInput struct {
	UserID          int
	OrderNo         string
	OriginPointType int
	TargetCenti     int64
	OperatorAdminID int
	SQLDB           *stdsql.DB
	Now             time.Time
}

// GrantDirectTx 在已开启的产品库事务内直接入账积分（供队列发放、订单支付履约与后台手工发放统一复用）。
// 当 EnforceOpIdempotency 为 true 且 IdempotencyKey 非空时，会校验防重与已退款乱序拦截，并先建凭证以保证流水 op_id 闭环关联。
func GrantDirectTx(ctx context.Context, client *ent.Client, input DirectGrantInput) (int, int64, error) {
	if input.PointsCenti <= 0 {
		return 0, 0, nil
	}
	if err := NewUserPointProvider(client).LockUserAnchor(ctx, input.UserID); err != nil {
		return 0, 0, err
	}
	idemKey := strings.TrimSpace(input.IdempotencyKey)
	var createdOpID int
	if input.EnforceOpIdempotency && idemKey != "" {
		ops := NewUserPointOpProvider(client)
		if _, err := ops.GetByIdempotencyKey(ctx, idemKey); err == nil {
			return 0, 0, nil
		} else if !ent.IsNotFound(err) {
			return 0, 0, err
		}
		if srcRef := strings.TrimSpace(input.SourceRef); srcRef != "" {
			if _, err := ops.GetByIdempotencyKey(ctx, "order_refund:"+srcRef); err == nil {
				return 0, 0, nil
			} else if !ent.IsNotFound(err) {
				return 0, 0, err
			}
		}
		op, opErr := client.UserPointOp.Create().
			SetOpNo(generateOpNo(input.Now)).
			SetUserID(input.UserID).
			SetOpType(sharedmodel.PointOpTypeGrant).
			SetBizType(input.BizType).
			SetIdempotencyKey(idemKey).
			SetPointsCenti(input.PointsCenti).
			SetPointType(input.PointType).
			SetStatus(sharedmodel.PointOpStatusPending).
			SetAllocations([]sharedmodel.PointAllocation{}).
			SetScene(strings.TrimSpace(input.Scene)).
			SetRemark(strings.TrimSpace(input.Remark)).
			SetOperatorType(normalizeOperatorType(input.OperatorType)).
			SetOperatorID(input.OperatorID).
			SetCreatedAt(input.Now).
			Save(ctx)
		if opErr != nil {
			return 0, 0, opErr
		}
		createdOpID = op.ID
		input.OpID = op.ID
	}
	var (
		bucketID    int
		actualCenti int64
		err         error
	)
	switch {
	case input.BizType == sharedmodel.PointBizActivity:
		bucketID, actualCenti, err = grantActivityBucketTx(ctx, client, input)
	case input.PointType == sharedmodel.PointTypePermanent:
		bucketID, actualCenti, err = grantPermanentBucketTx(ctx, client, input)
	default:
		bucketID, actualCenti, err = grantTemporaryBucketTx(ctx, client, input)
	}
	if err != nil {
		return 0, 0, err
	}
	if createdOpID > 0 {
		allocs := []sharedmodel.PointAllocation{}
		if actualCenti > 0 && bucketID > 0 {
			allocs = append(allocs, sharedmodel.PointAllocation{
				BucketID:    bucketID,
				PointType:   input.PointType,
				BizType:     input.BizType,
				PointsCenti: actualCenti,
			})
		}
		if _, opErr := client.UserPointOp.UpdateOneID(createdOpID).
			SetActualCenti(actualCenti).
			SetAllocations(allocs).
			SetStatus(sharedmodel.PointOpStatusSucceeded).
			SetCompletedAt(input.Now).
			Save(ctx); opErr != nil {
			return bucketID, actualCenti, opErr
		}
	}
	return bucketID, actualCenti, nil
}

// grantPermanentBucketTx 操作每用户物理唯一的永久积分记录并写入当年分表流水。
func grantPermanentBucketTx(ctx context.Context, client *ent.Client, input DirectGrantInput) (int, int64, error) {
	bucket, err := client.UserPoint.Query().
		Where(
			userpoint.UserIDEQ(input.UserID),
			userpoint.PointTypeEQ(sharedmodel.PointTypePermanent),
			predicate.UserPoint(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
	var after int64
	if err != nil {
		if !ent.IsNotFound(err) {
			return 0, 0, err
		}
		bucket, err = client.UserPoint.Create().
			SetUserID(input.UserID).
			SetPointType(sharedmodel.PointTypePermanent).
			SetBizType(sharedmodel.PointBizSystemGrant).
			SetTotalCenti(input.PointsCenti).
			SetBalanceCenti(input.PointsCenti).
			SetStatus(sharedmodel.PointBucketStatusActive).
			SetRemark("用户永久积分主账户").
			SetCreatedAt(input.Now).
			SetUpdatedAt(input.Now).
			Save(ctx)
		if err != nil {
			return 0, 0, err
		}
		after = input.PointsCenti
	} else {
		after = bucket.BalanceCenti + input.PointsCenti
		if err := client.UserPoint.Update().
			Where(userpoint.UserIDEQ(input.UserID), userpoint.IDEQ(bucket.ID)).
			SetTotalCenti(bucket.TotalCenti + input.PointsCenti).
			SetBalanceCenti(after).
			SetStatus(sharedmodel.PointBucketStatusActive).
			SetUpdatedAt(input.Now).
			Exec(ctx); err != nil {
			return 0, 0, err
		}
	}
	if err := NewUserPointLogProvider(client, input.SQLDB).Append(ctx, LogCreateInput{
		UserID:                  input.UserID,
		OpID:                    input.OpID,
		BucketID:                bucket.ID,
		PointType:               sharedmodel.PointTypePermanent,
		BizType:                 input.BizType,
		Direction:               sharedmodel.PointDirectionIn,
		PointsCenti:             input.PointsCenti,
		BucketBalanceAfterCenti: after,
		IdempotencyKey:          input.IdempotencyKey,
		Scene:                   input.Scene,
		Remark:                  input.Remark,
		OperatorType:            normalizeOperatorType(input.OperatorType),
		OperatorID:              input.OperatorID,
		CreatedAt:               input.Now,
	}); err != nil {
		return 0, 0, err
	}
	return bucket.ID, input.PointsCenti, nil
}

// grantActivityBucketTx 操作每用户唯一的活动积分池：已过期先清零记流水，再按配置上限封顶累加并在有实际增加时刷新有效期。
func grantActivityBucketTx(ctx context.Context, client *ent.Client, input DirectGrantInput) (int, int64, error) {
	setting := sharedmodel.NormalizePointsSetting(input.ActivitySetting)
	bucket, err := client.UserPoint.Query().
		Where(
			userpoint.UserIDEQ(input.UserID),
			userpoint.BizTypeEQ(sharedmodel.PointBizActivity),
			predicate.UserPoint(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
	var curBalance int64
	var curExpire *time.Time
	isNew := false
	if err != nil {
		if !ent.IsNotFound(err) {
			return 0, 0, err
		}
		isNew = true
	} else {
		curBalance = bucket.BalanceCenti
		curExpire = bucket.ExpireAt
	}

	expiredOld, actualAdd, newBalance, newExpire := sharedmodel.ComputeActivityGrant(
		curBalance, curExpire, input.PointsCenti, setting.ActivityMaxPoints.Centi(), setting.ActivityExpireDays, input.Now,
	)
	logs := NewUserPointLogProvider(client, input.SQLDB)
	if isNew {
		if actualAdd <= 0 {
			return 0, 0, nil
		}
		created, createErr := client.UserPoint.Create().
			SetUserID(input.UserID).
			SetPointType(sharedmodel.PointTypeTemporary).
			SetBizType(sharedmodel.PointBizActivity).
			SetTotalCenti(actualAdd).
			SetBalanceCenti(newBalance).
			SetExpireAt(newExpire).
			SetStatus(sharedmodel.PointBucketStatusActive).
			SetRemark("用户活动积分专属池").
			SetCreatedAt(input.Now).
			SetUpdatedAt(input.Now).
			Save(ctx)
		if createErr != nil {
			return 0, 0, createErr
		}
		bucket = created
	} else {
		upd := client.UserPoint.Update().
			Where(userpoint.UserIDEQ(input.UserID), userpoint.IDEQ(bucket.ID)).
			SetTotalCenti(bucket.TotalCenti + actualAdd).
			SetBalanceCenti(newBalance).
			SetStatus(sharedmodel.PointBucketStatusActive).
			SetUpdatedAt(input.Now)
		if !newExpire.IsZero() {
			upd = upd.SetExpireAt(newExpire)
		}
		if err := upd.Exec(ctx); err != nil {
			return 0, 0, err
		}
	}

	if expiredOld > 0 {
		if err := logs.Append(ctx, LogCreateInput{
			UserID:                  input.UserID,
			BucketID:                bucket.ID,
			PointType:               sharedmodel.PointTypeTemporary,
			BizType:                 sharedmodel.PointBizExpire,
			Direction:               sharedmodel.PointDirectionOut,
			PointsCenti:             expiredOld,
			BucketBalanceAfterCenti: 0,
			Scene:                   "activity_expire_reset",
			Remark:                  "活动积分过期自动清零",
			OperatorType:            sharedmodel.PointOperatorScheduler,
			CreatedAt:               input.Now,
		}); err != nil {
			return 0, 0, err
		}
	}
	if actualAdd > 0 {
		if err := logs.Append(ctx, LogCreateInput{
			UserID:                  input.UserID,
			OpID:                    input.OpID,
			BucketID:                bucket.ID,
			PointType:               sharedmodel.PointTypeTemporary,
			BizType:                 sharedmodel.PointBizActivity,
			Direction:               sharedmodel.PointDirectionIn,
			PointsCenti:             actualAdd,
			BucketBalanceAfterCenti: newBalance,
			IdempotencyKey:          input.IdempotencyKey,
			Scene:                   input.Scene,
			Remark:                  input.Remark,
			OperatorType:            normalizeOperatorType(input.OperatorType),
			OperatorID:              input.OperatorID,
			CreatedAt:               input.Now,
		}); err != nil {
			return 0, 0, err
		}
	}
	return bucket.ID, actualAdd, nil
}

// grantTemporaryBucketTx 为普通临时积分（如套餐购买/赠送/管理员限时发放）新建独立批次记录并写当年流水。
func grantTemporaryBucketTx(ctx context.Context, client *ent.Client, input DirectGrantInput) (int, int64, error) {
	expireAt := input.Now.AddDate(0, 0, sharedmodel.DefaultActivityPointsExpireDays)
	if input.ExpireAt != nil {
		expireAt = *input.ExpireAt
	}
	bucket, err := client.UserPoint.Create().
		SetUserID(input.UserID).
		SetPointType(sharedmodel.PointTypeTemporary).
		SetBizType(input.BizType).
		SetTotalCenti(input.PointsCenti).
		SetBalanceCenti(input.PointsCenti).
		SetExpireAt(expireAt).
		SetStatus(sharedmodel.PointBucketStatusActive).
		SetSourceRef(input.SourceRef).
		SetRemark(input.Remark).
		SetCreatedAt(input.Now).
		SetUpdatedAt(input.Now).
		Save(ctx)
	if err != nil {
		return 0, 0, err
	}
	if err := NewUserPointLogProvider(client, input.SQLDB).Append(ctx, LogCreateInput{
		UserID:                  input.UserID,
		OpID:                    input.OpID,
		BucketID:                bucket.ID,
		PointType:               sharedmodel.PointTypeTemporary,
		BizType:                 input.BizType,
		Direction:               sharedmodel.PointDirectionIn,
		PointsCenti:             input.PointsCenti,
		BucketBalanceAfterCenti: input.PointsCenti,
		IdempotencyKey:          input.IdempotencyKey,
		Scene:                   input.Scene,
		Remark:                  input.Remark,
		OperatorType:            normalizeOperatorType(input.OperatorType),
		OperatorID:              input.OperatorID,
		CreatedAt:               input.Now,
	}); err != nil {
		return 0, 0, err
	}
	return bucket.ID, input.PointsCenti, nil
}
