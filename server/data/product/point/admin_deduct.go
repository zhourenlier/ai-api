package point

import (
	"context"
	stdsql "database/sql"
	"strings"
	"time"

	"project.com/data/product/ent"
	"project.com/data/product/ent/userpoint"
	sharedmodel "project.com/model"
)

// AdminDeductInput 封装管理后台管理员同步手动核减/冲正用户积分所需参数。
type AdminDeductInput struct {
	UserID          int
	PointsCenti     int64
	AllowPartial    bool
	Remark          string
	OperatorAdminID int
	SQLDB           *stdsql.DB
	Now             time.Time
}

// AdminDeductResult 返回管理员手动核减的实际扣减额、操作凭证号与拆桶明细。
type AdminDeductResult struct {
	Op          *ent.UserPointOp
	ActualCenti int64
	Allocations []sharedmodel.PointAllocation
}

// AdminDeductDirectTx 在已开启的产品库事务内执行管理员手动核减/冲正积分：
// 严格避让在途 PendingDeduct 与桶级 frozen_centi 预占；默认余额不足返回 ErrInsufficientPoints，
// 开启 AllowPartial 时在净可用余额 > 0 的前提下扣尽至 0（绝不产生负余额）。
func AdminDeductDirectTx(ctx context.Context, client *ent.Client, input AdminDeductInput) (AdminDeductResult, error) {
	if input.PointsCenti <= 0 {
		return AdminDeductResult{}, ErrInsufficientPoints
	}
	bucketsProvider := NewUserPointProvider(client, input.SQLDB)
	if err := bucketsProvider.LockUserAnchor(ctx, input.UserID); err != nil {
		return AdminDeductResult{}, err
	}
	summary, err := bucketsProvider.GetSummary(ctx, input.UserID, input.Now)
	if err != nil {
		return AdminDeductResult{}, err
	}
	targetCenti := input.PointsCenti
	if summary.AvailableCenti < targetCenti {
		if !input.AllowPartial || summary.AvailableCenti <= 0 {
			return AdminDeductResult{}, ErrInsufficientPoints
		}
		targetCenti = summary.AvailableCenti
	}

	buckets, err := lockAvailableBucketsForDeduct(ctx, client, input.UserID, input.Now)
	if err != nil {
		return AdminDeductResult{}, err
	}
	opNo := generateOpNo(input.Now)
	idemKey := "admin_deduct:" + opNo
	remark := strings.TrimSpace(input.Remark)
	op, err := client.UserPointOp.Create().
		SetOpNo(opNo).
		SetUserID(input.UserID).
		SetOpType(sharedmodel.PointOpTypeDeduct).
		SetBizType(sharedmodel.PointBizAdminDeduct).
		SetIdempotencyKey(idemKey).
		SetPointsCenti(input.PointsCenti).
		SetStatus(sharedmodel.PointOpStatusPending).
		SetAllocations([]sharedmodel.PointAllocation{}).
		SetScene("admin_deduct").
		SetRemark(remark).
		SetOperatorType(sharedmodel.PointOperatorAdmin).
		SetOperatorID(input.OperatorAdminID).
		SetCreatedAt(input.Now).
		Save(ctx)
	if err != nil {
		return AdminDeductResult{}, err
	}

	remaining := targetCenti
	allocs := make([]sharedmodel.PointAllocation, 0, len(buckets))
	logs := NewUserPointLogProvider(client, input.SQLDB)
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
			Where(userpoint.UserIDEQ(input.UserID), userpoint.IDEQ(b.ID)).
			SetBalanceCenti(after).
			SetStatus(nextStatus).
			SetUpdatedAt(input.Now).
			Exec(ctx); err != nil {
			return AdminDeductResult{}, err
		}
		allocs = append(allocs, sharedmodel.PointAllocation{
			BucketID:    b.ID,
			PointType:   b.PointType,
			BizType:     b.BizType,
			PointsCenti: take,
		})
		if err := logs.Append(ctx, LogCreateInput{
			UserID:                  input.UserID,
			OpID:                    op.ID,
			BucketID:                b.ID,
			PointType:               b.PointType,
			BizType:                 sharedmodel.PointBizAdminDeduct,
			Direction:               sharedmodel.PointDirectionOut,
			PointsCenti:             take,
			BucketBalanceAfterCenti: after,
			IdempotencyKey:          idemKey,
			Scene:                   "admin_deduct",
			Remark:                  remark,
			OperatorType:            sharedmodel.PointOperatorAdmin,
			OperatorID:              input.OperatorAdminID,
			CreatedAt:               input.Now,
		}); err != nil {
			return AdminDeductResult{}, err
		}
		remaining -= take
	}
	actual := targetCenti - remaining
	done, err := client.UserPointOp.UpdateOneID(op.ID).
		SetActualCenti(actual).
		SetAllocations(allocs).
		SetStatus(sharedmodel.PointOpStatusSucceeded).
		SetCompletedAt(input.Now).
		Save(ctx)
	if err != nil {
		return AdminDeductResult{}, err
	}
	return AdminDeductResult{Op: done, ActualCenti: actual, Allocations: allocs}, nil
}
