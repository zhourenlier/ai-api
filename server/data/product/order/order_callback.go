package order

import (
	"context"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/ordercallback"
	sharedmodel "project.com/model"
)

// OrderCallbackCreateInput 描述创建订单支付/退款外部 HTTP 回调通知任务所需的字段。
type OrderCallbackCreateInput struct {
	OrderID    int
	OrderNo    string
	RefundNo   string
	EventType  int
	NotifyURL  string
	Payload    map[string]any
	MaxRetries int
}

// OrderCallbackListFilter 描述管理后台分页监控订单回调通知任务的过滤条件。
type OrderCallbackListFilter struct {
	OrderNo   string
	EventType *int
	Status    *int
	Offset    int
	Limit     int
}

// OrderCallbackProvider 封装 order_callbacks 表的幂等建单、状态流转、失败计数与后台手动重推重置能力。
type OrderCallbackProvider struct {
	client *ent.Client
}

// NewOrderCallbackProvider 基于产品子库 Ent 客户端构造订单回调通知任务 Provider。
func NewOrderCallbackProvider(client *ent.Client) *OrderCallbackProvider {
	return &OrderCallbackProvider{client: client}
}

// CreateOrGet 按 (order_no, event_type, refund_no) 使用 ON CONFLICT DO NOTHING 幂等创建或获取已存在的回调通知任务，安全支持在 PG 事务内调用。
func (p *OrderCallbackProvider) CreateOrGet(ctx context.Context, input OrderCallbackCreateInput) (*ent.OrderCallback, bool, error) {
	existing, err := p.client.OrderCallback.Query().
		Where(
			ordercallback.OrderNoEQ(input.OrderNo),
			ordercallback.EventTypeEQ(input.EventType),
			ordercallback.RefundNoEQ(input.RefundNo),
		).
		Only(ctx)
	if err == nil {
		return existing, false, nil
	}
	if !ent.IsNotFound(err) {
		return nil, false, err
	}
	maxRetries := input.MaxRetries
	if maxRetries <= 0 {
		maxRetries = sharedmodel.OrderCallbackDefaultMaxRetries
	}
	payload := input.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	if err := p.client.OrderCallback.Create().
		SetOrderID(input.OrderID).
		SetOrderNo(input.OrderNo).
		SetRefundNo(input.RefundNo).
		SetEventType(input.EventType).
		SetNotifyURL(input.NotifyURL).
		SetPayload(payload).
		SetResponseData(map[string]any{}).
		SetStatus(sharedmodel.OrderCallbackStatusPending).
		SetFailCount(0).
		SetMaxRetries(maxRetries).
		OnConflict(sql.ConflictColumns(
			ordercallback.FieldOrderNo,
			ordercallback.FieldEventType,
			ordercallback.FieldRefundNo,
		)).
		DoNothing().
		Exec(ctx); err != nil {
		return nil, false, err
	}
	row, getErr := p.client.OrderCallback.Query().
		Where(
			ordercallback.OrderNoEQ(input.OrderNo),
			ordercallback.EventTypeEQ(input.EventType),
			ordercallback.RefundNoEQ(input.RefundNo),
		).
		Only(ctx)
	if getErr != nil {
		return nil, false, getErr
	}
	return row, true, nil
}

// GetByID 按主键 ID 查询单条回调通知任务。
func (p *OrderCallbackProvider) GetByID(ctx context.Context, id int) (*ent.OrderCallback, error) {
	return p.client.OrderCallback.Get(ctx, id)
}

// List 按订单号、事件类型与回调状态分页查询回调通知任务列表。
func (p *OrderCallbackProvider) List(ctx context.Context, filter OrderCallbackListFilter) ([]*ent.OrderCallback, int, error) {
	query := p.client.OrderCallback.Query()
	if kw := strings.TrimSpace(filter.OrderNo); kw != "" {
		query = query.Where(ordercallback.OrderNoEQ(kw))
	}
	if filter.EventType != nil && *filter.EventType > 0 {
		query = query.Where(ordercallback.EventTypeEQ(*filter.EventType))
	}
	if filter.Status != nil {
		query = query.Where(ordercallback.StatusEQ(*filter.Status))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.
		Order(ent.Desc(ordercallback.FieldID)).
		Offset(filter.Offset).
		Limit(filter.Limit).
		All(ctx)
	return items, total, err
}

// MarkSucceeded 将回调通知任务标记为成功（status=1），记录 HTTP 状态码与对方返回数据。
func (p *OrderCallbackProvider) MarkSucceeded(ctx context.Context, id, httpCode int, responseData map[string]any, now time.Time) error {
	if responseData == nil {
		responseData = map[string]any{}
	}
	return p.client.OrderCallback.UpdateOneID(id).
		SetStatus(sharedmodel.OrderCallbackStatusSucceeded).
		SetLastHTTPCode(httpCode).
		SetLastError("").
		SetResponseData(responseData).
		SetSucceededAt(now).
		ClearNextRetryAt().
		SetUpdatedAt(now).
		Exec(ctx)
}

// RecordFailure 记录一次回调失败，递增 fail_count 并按是否达上限更新为重试中（2）或最终失败（3）。
func (p *OrderCallbackProvider) RecordFailure(ctx context.Context, id, failCount, maxRetries, httpCode int, lastErr string) (int, *time.Time, error) {
	now := time.Now().UTC()
	if len(lastErr) > 500 {
		lastErr = lastErr[:500]
	}
	nextStatus := sharedmodel.OrderCallbackStatusRetrying
	var nextRetryAt *time.Time
	if failCount >= maxRetries {
		nextStatus = sharedmodel.OrderCallbackStatusFailed
	} else {
		t := now.Add(sharedmodel.OrderCallbackRetryDelay(failCount))
		nextRetryAt = &t
	}
	upd := p.client.OrderCallback.UpdateOneID(id).
		SetStatus(nextStatus).
		SetFailCount(failCount).
		SetLastHTTPCode(httpCode).
		SetLastError(lastErr).
		SetUpdatedAt(now)
	if nextRetryAt != nil {
		upd.SetNextRetryAt(*nextRetryAt)
	} else {
		upd.ClearNextRetryAt()
	}
	return nextStatus, nextRetryAt, upd.Exec(ctx)
}

// ResetForManualRetry 在管理后台人工触发重推时，将非成功态回调重置为待发送（status=0）并保留历史失败计数或重新给与重试配额。
func (p *OrderCallbackProvider) ResetForManualRetry(ctx context.Context, id int, now time.Time) (*ent.OrderCallback, error) {
	row, err := p.client.OrderCallback.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	upd := p.client.OrderCallback.UpdateOneID(id).
		SetStatus(sharedmodel.OrderCallbackStatusPending).
		SetLastError("").
		ClearNextRetryAt().
		SetUpdatedAt(now)
	if row.FailCount >= row.MaxRetries {
		upd.SetMaxRetries(row.FailCount + 1)
	}
	return upd.Save(ctx)
}

// ListDueCallbacks 查询已到重试时间（status=2 且 next_retry_at<=now）或长时间滞留待发（status=0 且 updated_at<=pendingGraceBefore）的回调任务，作为无延迟插件时的兜底扫描。
func (p *OrderCallbackProvider) ListDueCallbacks(ctx context.Context, now, pendingGraceBefore time.Time, limit int) ([]*ent.OrderCallback, error) {
	if limit <= 0 {
		limit = 50
	}
	return p.client.OrderCallback.Query().
		Where(
			ordercallback.Or(
				ordercallback.And(
					ordercallback.StatusEQ(sharedmodel.OrderCallbackStatusRetrying),
					ordercallback.NextRetryAtLTE(now),
				),
				ordercallback.And(
					ordercallback.StatusEQ(sharedmodel.OrderCallbackStatusPending),
					ordercallback.UpdatedAtLTE(pendingGraceBefore),
				),
			),
		).
		Order(ent.Asc(ordercallback.FieldID)).
		Limit(limit).
		All(ctx)
}
