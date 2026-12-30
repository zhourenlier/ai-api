package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"project.com/conf"
	productdata "project.com/data/product"
	"project.com/data/product/ent"
	pointdata "project.com/data/product/point"
	sharedmodel "project.com/model"
	"project.com/services/api/model"
)

// PointRepository 定义用户端积分汇总、跨年流水查询、幂等扣退发放与两阶段预冻结/结算/解冻仓储接口。
type PointRepository interface {
	GetSummary(ctx context.Context, productID, userID int, now time.Time) (model.ClientPointSummary, error)
	ListLogs(ctx context.Context, productID, userID int, filter model.ClientPointLogFilter) (model.ClientPointLogPage, error)
	EnqueueDeduct(ctx context.Context, productID int, input PointDeductEnqueueInput) (PointOpEnqueueRecord, error)
	EnqueueRefund(ctx context.Context, productID int, input PointRefundEnqueueInput) (PointOpEnqueueRecord, error)
	EnqueueGrant(ctx context.Context, productID int, input PointGrantEnqueueInput) (PointOpEnqueueRecord, error)
	Freeze(ctx context.Context, productID int, input PointFreezeRepoInput) (PointOpEnqueueRecord, error)
	SettleFreeze(ctx context.Context, productID int, input PointSettleRepoInput) (PointOpEnqueueRecord, error)
	Unfreeze(ctx context.Context, productID int, input PointUnfreezeRepoInput) (PointOpEnqueueRecord, error)
	GetOpByIdempotencyKey(ctx context.Context, productID, userID, opType int, key string, now time.Time) (model.PointOpBrief, error)
}

// PointFreezeRepoInput 封装仓储层两阶段预冻结积分入参。
type PointFreezeRepoInput struct {
	UserID         int
	IdempotencyKey string
	PointsCenti    int64
	Scene          string
	Remark         string
	OperatorType   int
	Now            time.Time
}

// PointSettleRepoInput 封装仓储层两阶段按实消耗结算预冻结单入参。
type PointSettleRepoInput struct {
	UserID               int
	IdempotencyKey       string
	FreezeIdempotencyKey string
	PointsCenti          int64
	Scene                string
	Remark               string
	OperatorType         int
	Now                  time.Time
}

// PointUnfreezeRepoInput 封装仓储层两阶段取消解冻预冻结单入参。
type PointUnfreezeRepoInput struct {
	UserID               int
	IdempotencyKey       string
	FreezeIdempotencyKey string
	Remark               string
	OperatorType         int
	Now                  time.Time
}

// PointDeductEnqueueInput 封装仓储层扣积分预占入参（隔离底层 data/product/point 包）。
type PointDeductEnqueueInput struct {
	UserID         int
	IdempotencyKey string
	PointsCenti    int64
	Scene          string
	Remark         string
	OperatorType   int
	Now            time.Time
}

// PointRefundEnqueueInput 封装仓储层回退积分受理入参。
type PointRefundEnqueueInput struct {
	UserID               int
	IdempotencyKey       string
	DeductIdempotencyKey string
	PointsCenti          int64
	Remark               string
	OperatorType         int
	Now                  time.Time
}

// PointGrantEnqueueInput 封装仓储层发放积分受理入参。
type PointGrantEnqueueInput struct {
	UserID         int
	IdempotencyKey string
	PointType      int
	BizType        int
	PointsCenti    int64
	ExpireDays     int
	Scene          string
	Remark         string
	OperatorType   int
	Now            time.Time
}

// PointOpEnqueueRecord 封装仓储层返回的无 Ent 依赖积分操作受理结果。
type PointOpEnqueueRecord struct {
	OpID             int
	OpNo             string
	IdempotencyKey   string
	OpType           int
	Points           sharedmodel.PointAmount
	ActualPoints     sharedmodel.PointAmount
	AvailableBalance sharedmodel.PointAmount
	FrozenBalance    sharedmodel.PointAmount
	Status           int
	CreatedAt        time.Time
	Duplicate        bool
}

type pointRepository struct {
	products *productdata.ProductDBManager
	location *time.Location
}

// NewPointRepository 创建用户端积分仓储实现，并对齐配置时区以保证按年分区裁剪一致。
func NewPointRepository(products *productdata.ProductDBManager, cfg *conf.Configs) PointRepository {
	var loc *time.Location
	if cfg != nil {
		loc = cfg.Analytics.Location()
	} else {
		loc = productdata.ResolvePartitionLocation("")
	}
	return &pointRepository{products: products, location: loc}
}

// GetSummary 计算单个用户在当前产品下的实时有效积分汇总。
func (r *pointRepository) GetSummary(ctx context.Context, productID, userID int, now time.Time) (model.ClientPointSummary, error) {
	db, err := openClientProductDB(ctx, r.products, productID)
	if err != nil {
		return model.ClientPointSummary{}, err
	}
	sum, err := db.UserPoints().GetSummary(ctx, userID, now)
	if err != nil {
		return model.ClientPointSummary{}, model.NewError(model.ErrorInternal, "INTERNAL_ERROR", "查询用户积分汇总失败")
	}
	return model.ClientPointSummary{
		AvailableBalance:   sharedmodel.PointAmountFromCenti(sum.AvailableCenti),
		PermanentBalance:   sharedmodel.PointAmountFromCenti(sum.PermanentCenti),
		TemporaryBalance:   sharedmodel.PointAmountFromCenti(sum.TemporaryCenti),
		ActivityBalance:    sharedmodel.PointAmountFromCenti(sum.ActivityCenti),
		FrozenBalance:      sharedmodel.PointAmountFromCenti(sum.FrozenCenti),
		PendingDeduct:      sharedmodel.PointAmountFromCenti(sum.PendingDeductCenti),
		NearestExpireAt:    sum.NearestExpireAt,
		NearestExpirePoint: sharedmodel.PointAmountFromCenti(sum.NearestExpireCenti),
	}, nil
}

// ListLogs 支持跨年相邻双年表无缝分页（year=0）或指定单年表查询单个用户的积分变动记录。
func (r *pointRepository) ListLogs(ctx context.Context, productID, userID int, filter model.ClientPointLogFilter) (model.ClientPointLogPage, error) {
	db, err := openClientProductDB(ctx, r.products, productID)
	if err != nil {
		return model.ClientPointLogPage{}, err
	}
	res, err := db.UserPointLogs().WithLocation(r.location).ListCrossYear(ctx, pointdata.LogListFilter{
		Year:      filter.Year,
		UserID:    userID,
		BizType:   filter.BizType,
		Direction: filter.Direction,
		Page:      filter.Page,
		PageSize:  filter.PageSize,
	})
	if err != nil {
		return model.ClientPointLogPage{}, model.NewError(model.ErrorInternal, "INTERNAL_ERROR", "查询积分变动记录失败")
	}
	items := make([]model.ClientPointLogItem, 0, len(res.Items))
	for _, row := range res.Items {
		items = append(items, model.ClientPointLogItem{
			Year:               row.Year,
			ID:                 row.ID,
			BucketID:           row.BucketID,
			PointType:          row.PointType,
			PointTypeLabel:     sharedmodel.PointTypeLabel(row.PointType),
			BizType:            row.BizType,
			BizTypeLabel:       sharedmodel.PointBizTypeLabel(row.BizType),
			Direction:          row.Direction,
			Points:             sharedmodel.PointAmountFromCenti(row.PointsCenti),
			BucketBalanceAfter: sharedmodel.PointAmountFromCenti(row.BucketBalanceAfterCenti),
			IdempotencyKey:     row.IdempotencyKey,
			Scene:              row.Scene,
			Remark:             row.Remark,
			CreatedAt:          row.CreatedAt,
		})
	}
	return model.ClientPointLogPage{
		Items:             items,
		Total:             res.Total,
		ResolvedYear:      res.ResolvedYear,
		PrevYearAvailable: res.PrevYearAvailable,
	}, nil
}

// EnqueueDeduct 在产品子库事务内完成扣积分幂等查重与在途预占写入。
func (r *pointRepository) EnqueueDeduct(ctx context.Context, productID int, input PointDeductEnqueueInput) (PointOpEnqueueRecord, error) {
	db, err := openClientProductDB(ctx, r.products, productID)
	if err != nil {
		return PointOpEnqueueRecord{}, err
	}
	var res pointdata.EnqueueResult
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		var txErr error
		res, txErr = tx.UserPointOps().EnqueueDeductTx(ctx, pointdata.EnqueueDeductInput{
			UserID:         input.UserID,
			IdempotencyKey: input.IdempotencyKey,
			PointsCenti:    input.PointsCenti,
			Scene:          input.Scene,
			Remark:         input.Remark,
			OperatorType:   input.OperatorType,
			Now:            input.Now,
		})
		return txErr
	})
	if err != nil {
		if ent.IsConstraintError(err) {
			return recoverConcurrentPointOpConflict(ctx, db, pointOpConflictQuery{
				UserID:         input.UserID,
				OpType:         sharedmodel.PointOpTypeDeduct,
				BizType:        sharedmodel.PointBizConsume,
				PointsCenti:    input.PointsCenti,
				IdempotencyKey: input.IdempotencyKey,
				Now:            input.Now,
			})
		}
		return PointOpEnqueueRecord{}, mapPointOpError(err)
	}
	return toEnqueueRecord(res), nil
}

// EnqueueRefund 在产品子库事务内完成回退积分幂等查重、原扣费单核验与凭证写入。
func (r *pointRepository) EnqueueRefund(ctx context.Context, productID int, input PointRefundEnqueueInput) (PointOpEnqueueRecord, error) {
	db, err := openClientProductDB(ctx, r.products, productID)
	if err != nil {
		return PointOpEnqueueRecord{}, err
	}
	var res pointdata.EnqueueResult
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		var txErr error
		res, txErr = tx.UserPointOps().EnqueueRefundTx(ctx, pointdata.EnqueueRefundInput{
			UserID:               input.UserID,
			IdempotencyKey:       input.IdempotencyKey,
			DeductIdempotencyKey: input.DeductIdempotencyKey,
			PointsCenti:          input.PointsCenti,
			Remark:               input.Remark,
			OperatorType:         input.OperatorType,
			Now:                  input.Now,
		})
		return txErr
	})
	if err != nil {
		if ent.IsConstraintError(err) {
			return recoverConcurrentPointOpConflict(ctx, db, pointOpConflictQuery{
				UserID:            input.UserID,
				OpType:            sharedmodel.PointOpTypeRefund,
				PointsCenti:       input.PointsCenti,
				RefIdempotencyKey: strings.TrimSpace(input.DeductIdempotencyKey),
				IdempotencyKey:    input.IdempotencyKey,
				Now:               input.Now,
			})
		}
		return PointOpEnqueueRecord{}, mapPointOpError(err)
	}
	return toEnqueueRecord(res), nil
}

// EnqueueGrant 在产品子库事务内完成发放积分幂等查重与凭证写入。
func (r *pointRepository) EnqueueGrant(ctx context.Context, productID int, input PointGrantEnqueueInput) (PointOpEnqueueRecord, error) {
	db, err := openClientProductDB(ctx, r.products, productID)
	if err != nil {
		return PointOpEnqueueRecord{}, err
	}
	var res pointdata.EnqueueResult
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		var txErr error
		res, txErr = tx.UserPointOps().EnqueueGrantTx(ctx, pointdata.EnqueueGrantInput{
			UserID:         input.UserID,
			IdempotencyKey: input.IdempotencyKey,
			PointType:      input.PointType,
			BizType:        input.BizType,
			PointsCenti:    input.PointsCenti,
			ExpireDays:     input.ExpireDays,
			Scene:          input.Scene,
			Remark:         input.Remark,
			OperatorType:   input.OperatorType,
			Now:            input.Now,
		})
		return txErr
	})
	if err != nil {
		if ent.IsConstraintError(err) {
			return recoverConcurrentPointOpConflict(ctx, db, pointOpConflictQuery{
				UserID:         input.UserID,
				OpType:         sharedmodel.PointOpTypeGrant,
				BizType:        input.BizType,
				PointType:      input.PointType,
				PointsCenti:    input.PointsCenti,
				ExpireDays:     input.ExpireDays,
				IdempotencyKey: input.IdempotencyKey,
				Now:            input.Now,
			})
		}
		return PointOpEnqueueRecord{}, mapPointOpError(err)
	}
	return toEnqueueRecord(res), nil
}

// Freeze 在产品子库事务内执行两阶段桶级预冻结积分（不写消费流水，支持全表唯一幂等）。
func (r *pointRepository) Freeze(ctx context.Context, productID int, input PointFreezeRepoInput) (PointOpEnqueueRecord, error) {
	db, err := openClientProductDB(ctx, r.products, productID)
	if err != nil {
		return PointOpEnqueueRecord{}, err
	}
	var res pointdata.FreezeOpResult
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		var txErr error
		res, txErr = tx.FreezePointTx(ctx, pointdata.FreezeInput{
			UserID:         input.UserID,
			IdempotencyKey: input.IdempotencyKey,
			PointsCenti:    input.PointsCenti,
			Scene:          input.Scene,
			Remark:         input.Remark,
			OperatorType:   input.OperatorType,
			Now:            input.Now,
		})
		return txErr
	})
	if err != nil {
		if ent.IsConstraintError(err) {
			return recoverConcurrentPointOpConflict(ctx, db, pointOpConflictQuery{
				UserID:         input.UserID,
				OpType:         sharedmodel.PointOpTypeFreeze,
				PointsCenti:    input.PointsCenti,
				IdempotencyKey: input.IdempotencyKey,
				Now:            input.Now,
			})
		}
		return PointOpEnqueueRecord{}, mapPointOpError(err)
	}
	return toFreezeRecord(res), nil
}

// SettleFreeze 在产品子库事务内按实际消耗确认结算预冻结单并释放未用差额。
func (r *pointRepository) SettleFreeze(ctx context.Context, productID int, input PointSettleRepoInput) (PointOpEnqueueRecord, error) {
	db, err := openClientProductDB(ctx, r.products, productID)
	if err != nil {
		return PointOpEnqueueRecord{}, err
	}
	var res pointdata.FreezeOpResult
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		var txErr error
		res, txErr = tx.SettlePointFreezeTx(ctx, pointdata.SettleFreezeInput{
			UserID:               input.UserID,
			IdempotencyKey:       input.IdempotencyKey,
			FreezeIdempotencyKey: input.FreezeIdempotencyKey,
			PointsCenti:          input.PointsCenti,
			Scene:                input.Scene,
			Remark:               input.Remark,
			OperatorType:         input.OperatorType,
			Now:                  input.Now,
		})
		return txErr
	})
	if err != nil {
		if ent.IsConstraintError(err) {
			return recoverConcurrentPointOpConflict(ctx, db, pointOpConflictQuery{
				UserID:            input.UserID,
				OpType:            sharedmodel.PointOpTypeSettle,
				PointsCenti:       input.PointsCenti,
				RefIdempotencyKey: strings.TrimSpace(input.FreezeIdempotencyKey),
				IdempotencyKey:    input.IdempotencyKey,
				Now:               input.Now,
			})
		}
		return PointOpEnqueueRecord{}, mapPointOpError(err)
	}
	return toFreezeRecord(res), nil
}

// Unfreeze 在产品子库事务内全额取消解冻预冻结单（零消费流水污染）。
func (r *pointRepository) Unfreeze(ctx context.Context, productID int, input PointUnfreezeRepoInput) (PointOpEnqueueRecord, error) {
	db, err := openClientProductDB(ctx, r.products, productID)
	if err != nil {
		return PointOpEnqueueRecord{}, err
	}
	var res pointdata.FreezeOpResult
	err = db.WithTx(ctx, func(tx *productdata.ProductData) error {
		var txErr error
		res, txErr = tx.UnfreezePointTx(ctx, pointdata.UnfreezeInput{
			UserID:               input.UserID,
			IdempotencyKey:       input.IdempotencyKey,
			FreezeIdempotencyKey: input.FreezeIdempotencyKey,
			Remark:               input.Remark,
			OperatorType:         input.OperatorType,
			Now:                  input.Now,
		})
		return txErr
	})
	if err != nil {
		if ent.IsConstraintError(err) {
			return recoverConcurrentPointOpConflict(ctx, db, pointOpConflictQuery{
				UserID:            input.UserID,
				OpType:            sharedmodel.PointOpTypeUnfreeze,
				RefIdempotencyKey: strings.TrimSpace(input.FreezeIdempotencyKey),
				IdempotencyKey:    input.IdempotencyKey,
				Now:               input.Now,
			})
		}
		return PointOpEnqueueRecord{}, mapPointOpError(err)
	}
	return toFreezeRecord(res), nil
}

// pointOpConflictQuery 封装 WithTx 外层回查全表唯一约束冲突所需的定位与参数核验条件。
type pointOpConflictQuery struct {
	UserID            int
	OpType            int
	BizType           int
	PointType         int
	PointsCenti       int64
	ExpireDays        int
	RefIdempotencyKey string
	IdempotencyKey    string
	Now               time.Time
}

// recoverConcurrentPointOpConflict 在 WithTx 外层干净连接上回查 23505 全表唯一冲突：
// 跨用户返回 403；操作类型或核心参数不一致返回 409 IDEMPOTENCY_KEY_CONFLICT；完全一致时幂等返回。
func recoverConcurrentPointOpConflict(ctx context.Context, db *productdata.ProductData, query pointOpConflictQuery) (PointOpEnqueueRecord, error) {
	existing, err := db.UserPointOps().GetByIdempotencyKey(ctx, query.IdempotencyKey)
	if err != nil {
		return PointOpEnqueueRecord{}, model.NewError(model.ErrorInternal, "INTERNAL_ERROR", "积分操作受理失败")
	}
	if existing.UserID != query.UserID {
		return PointOpEnqueueRecord{}, model.NewError(model.ErrorForbidden, "POINT_OP_FORBIDDEN", "幂等键对应记录不属于当前用户")
	}
	if !matchesPointOpConflictQuery(existing, query) {
		return PointOpEnqueueRecord{}, model.NewError(model.ErrorConflict, "IDEMPOTENCY_KEY_CONFLICT", "幂等字符已被用于其他积分操作或不同参数")
	}
	sum, sumErr := db.UserPoints().GetSummary(ctx, query.UserID, query.Now)
	if sumErr != nil {
		return PointOpEnqueueRecord{}, model.NewError(model.ErrorInternal, "INTERNAL_ERROR", "查询用户积分余额失败")
	}
	rec := toEnqueueRecord(pointdata.EnqueueResult{
		Op:                  existing,
		Duplicate:           true,
		AvailableAfterCenti: sum.AvailableCenti,
	})
	rec.FrozenBalance = sharedmodel.PointAmountFromCenti(sum.FrozenCenti)
	return rec, nil
}

// matchesPointOpConflictQuery 核验已存在的积分操作单与本次请求的操作类型及核心参数是否完全一致。
func matchesPointOpConflictQuery(existing *ent.UserPointOp, query pointOpConflictQuery) bool {
	if existing.OpType != query.OpType {
		return false
	}
	switch query.OpType {
	case sharedmodel.PointOpTypeDeduct:
		return existing.BizType == query.BizType && existing.PointsCenti == query.PointsCenti
	case sharedmodel.PointOpTypeRefund:
		return existing.RefIdempotencyKey == query.RefIdempotencyKey &&
			(query.PointsCenti <= 0 || existing.PointsCenti == query.PointsCenti)
	case sharedmodel.PointOpTypeGrant:
		return existing.BizType == query.BizType &&
			existing.PointType == query.PointType &&
			existing.PointsCenti == query.PointsCenti &&
			existing.ExpireDays == query.ExpireDays
	case sharedmodel.PointOpTypeFreeze:
		return existing.PointsCenti == query.PointsCenti
	case sharedmodel.PointOpTypeSettle:
		return existing.RefIdempotencyKey == query.RefIdempotencyKey && existing.PointsCenti == query.PointsCenti
	case sharedmodel.PointOpTypeUnfreeze:
		return existing.RefIdempotencyKey == query.RefIdempotencyKey
	default:
		return false
	}
}

// GetOpByIdempotencyKey 按全表唯一幂等键（及可选 opType 过滤）查询单笔积分异步操作的简洁状态。
func (r *pointRepository) GetOpByIdempotencyKey(ctx context.Context, productID, userID, opType int, key string, now time.Time) (model.PointOpBrief, error) {
	db, err := openClientProductDB(ctx, r.products, productID)
	if err != nil {
		return model.PointOpBrief{}, err
	}
	op, err := db.UserPointOps().GetByIdempotencyKey(ctx, key)
	if err != nil {
		if ent.IsNotFound(err) {
			return model.PointOpBrief{}, model.NewError(model.ErrorNotFound, "POINT_OP_NOT_FOUND", "积分操作记录不存在")
		}
		return model.PointOpBrief{}, model.NewError(model.ErrorInternal, "INTERNAL_ERROR", "查询积分操作记录失败")
	}
	if opType > 0 && op.OpType != opType {
		return model.PointOpBrief{}, model.NewError(model.ErrorNotFound, "POINT_OP_NOT_FOUND", "积分操作记录不存在")
	}
	if op.UserID != userID {
		return model.PointOpBrief{}, model.NewError(model.ErrorForbidden, "POINT_OP_FORBIDDEN", "无权查询其他用户的积分操作记录")
	}
	sum, err := db.UserPoints().GetSummary(ctx, userID, now)
	if err != nil {
		return model.PointOpBrief{}, model.NewError(model.ErrorInternal, "INTERNAL_ERROR", "查询用户积分余额失败")
	}
	return model.PointOpBrief{
		OpNo:             op.OpNo,
		IdempotencyKey:   op.IdempotencyKey,
		OpType:           sharedmodel.PointOpTypeName(op.OpType),
		Points:           sharedmodel.PointAmountFromCenti(op.PointsCenti),
		ActualPoints:     sharedmodel.PointAmountFromCenti(op.ActualCenti),
		AvailableBalance: sharedmodel.PointAmountFromCenti(sum.AvailableCenti),
		FrozenBalance:    sharedmodel.PointAmountFromCenti(sum.FrozenCenti),
		Status:           op.Status,
	}, nil
}

// toFreezeRecord 将两阶段预冻结/结算/解冻事务结果转换为仓储层统一记录结构。
func toFreezeRecord(res pointdata.FreezeOpResult) PointOpEnqueueRecord {
	return PointOpEnqueueRecord{
		OpID:             res.Op.ID,
		OpNo:             res.Op.OpNo,
		IdempotencyKey:   res.Op.IdempotencyKey,
		OpType:           res.Op.OpType,
		Points:           sharedmodel.PointAmountFromCenti(res.Op.PointsCenti),
		ActualPoints:     sharedmodel.PointAmountFromCenti(res.Op.ActualCenti),
		AvailableBalance: sharedmodel.PointAmountFromCenti(res.AvailableAfterCenti),
		FrozenBalance:    sharedmodel.PointAmountFromCenti(res.FrozenAfterCenti),
		Status:           res.Op.Status,
		CreatedAt:        res.Op.CreatedAt,
		Duplicate:        res.Duplicate,
	}
}

// toEnqueueRecord 将底层 Ent 操作凭证受理结果转换为无 Ent 依赖的仓储结构体。
func toEnqueueRecord(res pointdata.EnqueueResult) PointOpEnqueueRecord {
	return PointOpEnqueueRecord{
		OpID:             res.Op.ID,
		OpNo:             res.Op.OpNo,
		IdempotencyKey:   res.Op.IdempotencyKey,
		OpType:           res.Op.OpType,
		Points:           sharedmodel.PointAmountFromCenti(res.Op.PointsCenti),
		ActualPoints:     sharedmodel.PointAmountFromCenti(res.Op.ActualCenti),
		AvailableBalance: sharedmodel.PointAmountFromCenti(res.AvailableAfterCenti),
		Status:           res.Op.Status,
		CreatedAt:        res.Op.CreatedAt,
		Duplicate:        res.Duplicate,
	}
}

// mapPointOpError 将底层积分数据层哨兵错误映射为稳定的客户端业务错误码。
func mapPointOpError(err error) error {
	switch {
	case errors.Is(err, pointdata.ErrInsufficientPoints):
		return model.NewError(model.ErrorConflict, "INSUFFICIENT_POINTS", "可用积分余额不足")
	case errors.Is(err, pointdata.ErrPointOpNotFound):
		return model.NewError(model.ErrorNotFound, "POINT_OP_NOT_FOUND", "原扣费积分操作记录不存在")
	case errors.Is(err, pointdata.ErrPointOpNotSucceeded):
		return model.NewError(model.ErrorConflict, "POINT_OP_NOT_READY", "原扣费操作尚在队列处理中或未成功，请稍后重试回退")
	case errors.Is(err, pointdata.ErrPointOpNotRefundable):
		return model.NewError(model.ErrorConflict, "POINT_OP_NOT_REFUNDABLE", "仅业务消费扣费记录支持原路回退")
	case errors.Is(err, pointdata.ErrPointRefundExceeded):
		return model.NewError(model.ErrorConflict, "POINT_REFUND_EXCEEDED", "回退积分数超过剩余可退额度")
	case errors.Is(err, pointdata.ErrPointUserMismatch):
		return model.NewError(model.ErrorForbidden, "POINT_OP_FORBIDDEN", "幂等键对应记录不属于当前用户")
	case errors.Is(err, pointdata.ErrPointIdempotencyConflict):
		return model.NewError(model.ErrorConflict, "IDEMPOTENCY_KEY_CONFLICT", "幂等字符已被用于其他积分操作或不同参数")
	case errors.Is(err, pointdata.ErrPointFreezeNotActive):
		return model.NewError(model.ErrorConflict, "POINT_FREEZE_NOT_ACTIVE", "原预冻结单已结算或已解冻取消")
	case errors.Is(err, pointdata.ErrPointFreezeSettleExceeded):
		return model.NewError(model.ErrorConflict, "POINT_FREEZE_SETTLE_EXCEEDED", "实际结算积分超过原预冻结总额")
	case ent.IsNotFound(err):
		return model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	default:
		return model.NewError(model.ErrorInternal, "INTERNAL_ERROR", "积分操作受理失败")
	}
}
