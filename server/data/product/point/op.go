package point

import (
	"context"
	"strings"
	"time"

	"project.com/data/product/ent"
	"project.com/data/product/ent/userpointop"
	sharedmodel "project.com/model"
)

// EnqueueDeductInput 封装扣积分幂等受理与在途预占所需参数。
type EnqueueDeductInput struct {
	UserID         int
	IdempotencyKey string
	PointsCenti    int64
	Scene          string
	Remark         string
	OperatorType   int
	OperatorID     int
	Now            time.Time
}

// EnqueueRefundInput 封装回退积分幂等受理所需参数（PointsCenti 为 0 表示整笔全额回退剩余可退积分）。
type EnqueueRefundInput struct {
	UserID               int
	IdempotencyKey       string
	DeductIdempotencyKey string
	PointsCenti          int64
	Remark               string
	OperatorType         int
	OperatorID           int
	Now                  time.Time
}

// EnqueueGrantInput 封装异步发放积分幂等受理所需参数。
type EnqueueGrantInput struct {
	UserID         int
	IdempotencyKey string
	PointType      int
	BizType        int
	PointsCenti    int64
	ExpireDays     int
	Scene          string
	Remark         string
	OperatorType   int
	OperatorID     int
	Now            time.Time
}

// UserPointOpProvider 封装 user_point_ops 表的跨年全局幂等受理、查询与滞留巡检能力。
type UserPointOpProvider struct {
	client *ent.Client
}

// NewUserPointOpProvider 基于产品子库 Ent 客户端构造积分操作凭证 Provider。
func NewUserPointOpProvider(client *ent.Client) *UserPointOpProvider {
	return &UserPointOpProvider{client: client}
}

// GetByIdempotencyKey 按全表唯一幂等字符串精确查询单笔积分操作凭证。
func (p *UserPointOpProvider) GetByIdempotencyKey(ctx context.Context, key string) (*ent.UserPointOp, error) {
	return p.client.UserPointOp.Query().
		Where(userpointop.IdempotencyKeyEQ(strings.TrimSpace(key))).
		Only(ctx)
}

// GetByID 按主键查询单笔积分操作凭证。
func (p *UserPointOpProvider) GetByID(ctx context.Context, opID int) (*ent.UserPointOp, error) {
	return p.client.UserPointOp.Get(ctx, opID)
}

// OpListFilter 定义管理端分页查询 user_point_ops 操作凭证的多维过滤条件。
type OpListFilter struct {
	UserID            int
	OpType            int
	BizType           int
	Status            int
	IdempotencyKey    string
	RefIdempotencyKey string
	Page              int
	PageSize          int
}

// List 按用户、操作类型、业务类型、状态与幂等键分页查询积分操作凭证，按主键倒序返回。
func (p *UserPointOpProvider) List(ctx context.Context, filter OpListFilter) ([]*ent.UserPointOp, int, error) {
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	query := p.client.UserPointOp.Query()
	if filter.UserID > 0 {
		query = query.Where(userpointop.UserIDEQ(filter.UserID))
	}
	if filter.OpType > 0 {
		query = query.Where(userpointop.OpTypeEQ(filter.OpType))
	}
	if filter.BizType > 0 {
		query = query.Where(userpointop.BizTypeEQ(filter.BizType))
	}
	if filter.Status > 0 {
		query = query.Where(userpointop.StatusEQ(filter.Status))
	}
	if key := strings.TrimSpace(filter.IdempotencyKey); key != "" {
		query = query.Where(userpointop.IdempotencyKeyEQ(key))
	}
	if ref := strings.TrimSpace(filter.RefIdempotencyKey); ref != "" {
		query = query.Where(userpointop.RefIdempotencyKeyEQ(ref))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil || total == 0 {
		return []*ent.UserPointOp{}, total, err
	}
	items, err := query.Order(ent.Desc(userpointop.FieldID)).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	return items, total, err
}

// ListStuckPending 查询超过指定阈值仍处于处理中（status=1）的异步队列滞留积分操作单（仅限扣减/回退/发放），供 Worker 定时自愈补发。
func (p *UserPointOpProvider) ListStuckPending(ctx context.Context, createdBefore time.Time, limit int) ([]*ent.UserPointOp, error) {
	if limit <= 0 {
		limit = 50
	}
	return p.client.UserPointOp.Query().
		Where(
			userpointop.StatusEQ(sharedmodel.PointOpStatusPending),
			userpointop.OpTypeIn(
				sharedmodel.PointOpTypeDeduct,
				sharedmodel.PointOpTypeRefund,
				sharedmodel.PointOpTypeGrant,
			),
			userpointop.BizTypeNotIn(
				sharedmodel.PointBizAdminDeduct,
				sharedmodel.PointBizOrderRefund,
			),
			userpointop.CreatedAtLTE(createdBefore),
		).
		Order(ent.Asc(userpointop.FieldCreatedAt), ent.Asc(userpointop.FieldID)).
		Limit(limit).
		All(ctx)
}

// EnqueueDeductTx 在单用户锚点行锁下校验幂等与实时可用余额（减去在途待扣额），写入 pending 扣费凭证防止并发超扣。
func (p *UserPointOpProvider) EnqueueDeductTx(ctx context.Context, input EnqueueDeductInput) (EnqueueResult, error) {
	buckets := NewUserPointProvider(p.client)
	if err := buckets.LockUserAnchor(ctx, input.UserID); err != nil {
		return EnqueueResult{}, err
	}
	existing, err := p.GetByIdempotencyKey(ctx, input.IdempotencyKey)
	if err == nil {
		if existing.UserID != input.UserID {
			return EnqueueResult{}, ErrPointUserMismatch
		}
		if existing.OpType != sharedmodel.PointOpTypeDeduct ||
			existing.BizType != sharedmodel.PointBizConsume ||
			existing.PointsCenti != input.PointsCenti {
			return EnqueueResult{}, ErrPointIdempotencyConflict
		}
		summary, sumErr := buckets.GetSummary(ctx, input.UserID, input.Now)
		if sumErr != nil {
			return EnqueueResult{}, sumErr
		}
		return EnqueueResult{Op: existing, Duplicate: true, AvailableAfterCenti: summary.AvailableCenti}, nil
	}
	if !ent.IsNotFound(err) {
		return EnqueueResult{}, err
	}
	summary, err := buckets.GetSummary(ctx, input.UserID, input.Now)
	if err != nil {
		return EnqueueResult{}, err
	}
	if summary.AvailableCenti < input.PointsCenti {
		return EnqueueResult{AvailableAfterCenti: summary.AvailableCenti}, ErrInsufficientPoints
	}
	op, err := p.client.UserPointOp.Create().
		SetOpNo(generateOpNo(input.Now)).
		SetUserID(input.UserID).
		SetOpType(sharedmodel.PointOpTypeDeduct).
		SetBizType(sharedmodel.PointBizConsume).
		SetIdempotencyKey(strings.TrimSpace(input.IdempotencyKey)).
		SetPointsCenti(input.PointsCenti).
		SetStatus(sharedmodel.PointOpStatusPending).
		SetAllocations([]sharedmodel.PointAllocation{}).
		SetScene(strings.TrimSpace(input.Scene)).
		SetRemark(strings.TrimSpace(input.Remark)).
		SetOperatorType(normalizeOperatorType(input.OperatorType)).
		SetOperatorID(input.OperatorID).
		SetCreatedAt(input.Now).
		Save(ctx)
	if err != nil {
		return EnqueueResult{}, err
	}
	return EnqueueResult{
		Op:                  op,
		Duplicate:           false,
		AvailableAfterCenti: summary.AvailableCenti - input.PointsCenti,
	}, nil
}

// EnqueueRefundTx 在单用户锚点行锁下校验原扣费单归属、可退余额与幂等性，写入 pending 回退凭证交由队列原路退回。
func (p *UserPointOpProvider) EnqueueRefundTx(ctx context.Context, input EnqueueRefundInput) (EnqueueResult, error) {
	buckets := NewUserPointProvider(p.client)
	if err := buckets.LockUserAnchor(ctx, input.UserID); err != nil {
		return EnqueueResult{}, err
	}
	existing, err := p.GetByIdempotencyKey(ctx, input.IdempotencyKey)
	if err == nil {
		if existing.UserID != input.UserID {
			return EnqueueResult{}, ErrPointUserMismatch
		}
		if existing.OpType != sharedmodel.PointOpTypeRefund ||
			existing.RefIdempotencyKey != strings.TrimSpace(input.DeductIdempotencyKey) ||
			(input.PointsCenti > 0 && existing.PointsCenti != input.PointsCenti) {
			return EnqueueResult{}, ErrPointIdempotencyConflict
		}
		summary, sumErr := buckets.GetSummary(ctx, input.UserID, input.Now)
		if sumErr != nil {
			return EnqueueResult{}, sumErr
		}
		return EnqueueResult{Op: existing, Duplicate: true, AvailableAfterCenti: summary.AvailableCenti}, nil
	}
	if !ent.IsNotFound(err) {
		return EnqueueResult{}, err
	}
	orig, err := p.GetByIdempotencyKey(ctx, input.DeductIdempotencyKey)
	if err != nil {
		if ent.IsNotFound(err) {
			return EnqueueResult{}, ErrPointOpNotFound
		}
		return EnqueueResult{}, err
	}
	if orig.UserID != input.UserID {
		return EnqueueResult{}, ErrPointUserMismatch
	}
	if (orig.OpType != sharedmodel.PointOpTypeDeduct && orig.OpType != sharedmodel.PointOpTypeSettle) ||
		orig.BizType != sharedmodel.PointBizConsume {
		return EnqueueResult{}, ErrPointOpNotRefundable
	}
	if orig.Status != sharedmodel.PointOpStatusSucceeded {
		return EnqueueResult{}, ErrPointOpNotSucceeded
	}
	pendingRefunds, err := p.sumPendingRefundCenti(ctx, orig.IdempotencyKey)
	if err != nil {
		return EnqueueResult{}, err
	}
	refundableBase := orig.ActualCenti
	if refundableBase <= 0 && orig.OpType == sharedmodel.PointOpTypeDeduct {
		refundableBase = orig.PointsCenti
	}
	remaining := refundableBase - orig.RefundedCenti - pendingRefunds
	targetCenti := input.PointsCenti
	if targetCenti <= 0 {
		targetCenti = remaining
	}
	if targetCenti <= 0 || targetCenti > remaining {
		return EnqueueResult{}, ErrPointRefundExceeded
	}
	op, err := p.client.UserPointOp.Create().
		SetOpNo(generateOpNo(input.Now)).
		SetUserID(input.UserID).
		SetOpType(sharedmodel.PointOpTypeRefund).
		SetBizType(sharedmodel.PointBizRefund).
		SetIdempotencyKey(strings.TrimSpace(input.IdempotencyKey)).
		SetRefIdempotencyKey(orig.IdempotencyKey).
		SetPointsCenti(targetCenti).
		SetStatus(sharedmodel.PointOpStatusPending).
		SetAllocations([]sharedmodel.PointAllocation{}).
		SetScene(orig.Scene).
		SetRemark(strings.TrimSpace(input.Remark)).
		SetOperatorType(normalizeOperatorType(input.OperatorType)).
		SetOperatorID(input.OperatorID).
		SetCreatedAt(input.Now).
		Save(ctx)
	if err != nil {
		return EnqueueResult{}, err
	}
	summary, err := buckets.GetSummary(ctx, input.UserID, input.Now)
	if err != nil {
		return EnqueueResult{}, err
	}
	return EnqueueResult{Op: op, Duplicate: false, AvailableAfterCenti: summary.AvailableCenti}, nil
}

// EnqueueGrantTx 在单用户锚点行锁下写入 pending 积分发放凭证（支持活动积分、临时积分与永久积分），交由队列统一入账。
func (p *UserPointOpProvider) EnqueueGrantTx(ctx context.Context, input EnqueueGrantInput) (EnqueueResult, error) {
	buckets := NewUserPointProvider(p.client)
	if err := buckets.LockUserAnchor(ctx, input.UserID); err != nil {
		return EnqueueResult{}, err
	}
	existing, err := p.GetByIdempotencyKey(ctx, input.IdempotencyKey)
	if err == nil {
		if existing.UserID != input.UserID {
			return EnqueueResult{}, ErrPointUserMismatch
		}
		if existing.OpType != sharedmodel.PointOpTypeGrant ||
			existing.BizType != input.BizType ||
			existing.PointType != input.PointType ||
			existing.PointsCenti != input.PointsCenti ||
			existing.ExpireDays != input.ExpireDays {
			return EnqueueResult{}, ErrPointIdempotencyConflict
		}
		summary, sumErr := buckets.GetSummary(ctx, input.UserID, input.Now)
		if sumErr != nil {
			return EnqueueResult{}, sumErr
		}
		return EnqueueResult{Op: existing, Duplicate: true, AvailableAfterCenti: summary.AvailableCenti}, nil
	}
	if !ent.IsNotFound(err) {
		return EnqueueResult{}, err
	}
	op, err := p.client.UserPointOp.Create().
		SetOpNo(generateOpNo(input.Now)).
		SetUserID(input.UserID).
		SetOpType(sharedmodel.PointOpTypeGrant).
		SetBizType(input.BizType).
		SetIdempotencyKey(strings.TrimSpace(input.IdempotencyKey)).
		SetPointsCenti(input.PointsCenti).
		SetPointType(input.PointType).
		SetExpireDays(input.ExpireDays).
		SetStatus(sharedmodel.PointOpStatusPending).
		SetAllocations([]sharedmodel.PointAllocation{}).
		SetScene(strings.TrimSpace(input.Scene)).
		SetRemark(strings.TrimSpace(input.Remark)).
		SetOperatorType(normalizeOperatorType(input.OperatorType)).
		SetOperatorID(input.OperatorID).
		SetCreatedAt(input.Now).
		Save(ctx)
	if err != nil {
		return EnqueueResult{}, err
	}
	summary, err := buckets.GetSummary(ctx, input.UserID, input.Now)
	if err != nil {
		return EnqueueResult{}, err
	}
	return EnqueueResult{Op: op, Duplicate: false, AvailableAfterCenti: summary.AvailableCenti}, nil
}

// sumPendingRefundCenti 汇总针对同一原扣费单尚未落账的在途回退总额（单列投影减少网络与内存分配）。
func (p *UserPointOpProvider) sumPendingRefundCenti(ctx context.Context, deductKey string) (int64, error) {
	var values []int64
	err := p.client.UserPointOp.Query().
		Where(
			userpointop.OpTypeEQ(sharedmodel.PointOpTypeRefund),
			userpointop.RefIdempotencyKeyEQ(deductKey),
			userpointop.StatusEQ(sharedmodel.PointOpStatusPending),
		).
		Select(userpointop.FieldPointsCenti).
		Scan(ctx, &values)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, v := range values {
		total += v
	}
	return total, nil
}

// normalizeOperatorType 将缺省操作人类型规整为系统/子系统枚举值。
func normalizeOperatorType(opType int) int {
	if opType <= 0 {
		return sharedmodel.PointOperatorSystem
	}
	return opType
}
