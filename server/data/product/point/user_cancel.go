package point

import (
	"context"
	stdsql "database/sql"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/predicate"
	"project.com/data/product/ent/userpoint"
	"project.com/data/product/ent/userpointop"
	sharedmodel "project.com/model"
)

// UserCancelPointsInput 封装账号注销时清零用户积分资产与记录注销快照的参数。
type UserCancelPointsInput struct {
	UserID       int
	OperatorType int
	OperatorID   int
	Reason       string
	SQLDB        *stdsql.DB
	Now          time.Time
}

// UserCancelPointsSnapshot 记录账号注销时刻用户积分的完整余额快照（单位 0.01 积分 centi）。
type UserCancelPointsSnapshot struct {
	AvailableCenti     int64 `json:"available_centi"`
	PermanentCenti     int64 `json:"permanent_centi"`
	TemporaryCenti     int64 `json:"temporary_centi"`
	ActivityCenti      int64 `json:"activity_centi"`
	FrozenCenti        int64 `json:"frozen_centi"`
	PendingDeductCenti int64 `json:"pending_deduct_centi"`
	ClearedCenti       int64 `json:"cleared_centi"`
	ExpiredCenti       int64 `json:"expired_centi"`
}

// SettleUserCancellationTx 在已持有用户主表行锁的注销事务内：
// 1. 采集注销前积分快照；2. 取消所有未结算的冻结单；3. 已过期未清理临时桶补写到期流水；
// 4. 将全部剩余有效积分清零并写入当年账号注销清零流水。
func SettleUserCancellationTx(
	ctx context.Context,
	client *ent.Client,
	input UserCancelPointsInput,
) (UserCancelPointsSnapshot, error) {
	summary, err := NewUserPointProvider(client, input.SQLDB).GetSummary(ctx, input.UserID, input.Now)
	if err != nil {
		return UserCancelPointsSnapshot{}, err
	}
	snap := UserCancelPointsSnapshot{
		AvailableCenti:     summary.AvailableCenti,
		PermanentCenti:     summary.PermanentCenti,
		TemporaryCenti:     summary.TemporaryCenti,
		ActivityCenti:      summary.ActivityCenti,
		FrozenCenti:        summary.FrozenCenti,
		PendingDeductCenti: summary.PendingDeductCenti,
	}

	if err := cancelUserFrozenOpsTx(ctx, client, input.UserID, input.Now); err != nil {
		return snap, err
	}
	buckets, err := client.UserPoint.Query().
		Where(
			userpoint.UserIDEQ(input.UserID),
			userpoint.BalanceCentiGT(0),
			predicate.UserPoint(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Order(ent.Asc(userpoint.FieldID)).
		All(ctx)
	if err != nil || len(buckets) == 0 {
		return snap, err
	}

	logs := NewUserPointLogProvider(client, input.SQLDB)
	remark := "账号注销积分清零"
	if input.Reason != "" {
		remark = appendPointFailRemark(remark, input.Reason)
	}
	for _, b := range buckets {
		isExpired := b.PointType == sharedmodel.PointTypeTemporary && (b.ExpireAt == nil || !b.ExpireAt.After(input.Now))
		nextStatus := sharedmodel.PointBucketStatusActive
		bizType := sharedmodel.PointBizUserCancel
		scene := "user_cancel"
		logRemark := remark
		operatorType := normalizeOperatorType(input.OperatorType)
		operatorID := input.OperatorID

		if isExpired {
			bizType = sharedmodel.PointBizExpire
			scene = "point_expire"
			logRemark = "临时积分到期自动失效"
			operatorType = sharedmodel.PointOperatorScheduler
			operatorID = 0
			if b.BizType != sharedmodel.PointBizActivity {
				nextStatus = sharedmodel.PointBucketStatusExpired
			}
			snap.ExpiredCenti += b.BalanceCenti
		} else {
			if b.PointType == sharedmodel.PointTypeTemporary && b.BizType != sharedmodel.PointBizActivity {
				nextStatus = sharedmodel.PointBucketStatusExhausted
			}
			snap.ClearedCenti += b.BalanceCenti
		}

		if err := client.UserPoint.Update().
			Where(userpoint.UserIDEQ(b.UserID), userpoint.IDEQ(b.ID)).
			SetBalanceCenti(0).
			SetFrozenCenti(0).
			SetStatus(nextStatus).
			SetUpdatedAt(input.Now).
			Exec(ctx); err != nil {
			return snap, err
		}
		if err := logs.Append(ctx, LogCreateInput{
			UserID:                  b.UserID,
			BucketID:                b.ID,
			PointType:               b.PointType,
			BizType:                 bizType,
			Direction:               sharedmodel.PointDirectionOut,
			PointsCenti:             b.BalanceCenti,
			BucketBalanceAfterCenti: 0,
			Scene:                   scene,
			Remark:                  logRemark,
			OperatorType:            operatorType,
			OperatorID:              operatorID,
			CreatedAt:               input.Now,
		}); err != nil {
			return snap, err
		}
	}
	return snap, nil
}

// cancelUserFrozenOpsTx 在账号注销事务内将目标用户所有处于冻结中的预冻结单统一标记为已解冻取消。
func cancelUserFrozenOpsTx(ctx context.Context, client *ent.Client, userID int, now time.Time) error {
	_, err := client.UserPointOp.Update().
		Where(
			userpointop.UserIDEQ(userID),
			userpointop.OpTypeEQ(sharedmodel.PointOpTypeFreeze),
			userpointop.StatusEQ(sharedmodel.PointOpStatusFrozen),
		).
		SetStatus(sharedmodel.PointOpStatusCancelled).
		SetRemark("账号注销自动取消预冻结").
		SetCompletedAt(now).
		Save(ctx)
	return err
}
