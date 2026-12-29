package order

import (
	"context"
	"strings"
	"time"

	"project.com/data/product/ent"
	"project.com/data/product/ent/orderrefund"
	sharedmodel "project.com/model"
)

// OrderRefundCreateInput 描述创建订单退款单所需的持久化字段。
type OrderRefundCreateInput struct {
	RefundNo        string
	OrderID         int
	OrderNo         string
	UserID          int
	PayChannel      int
	PayAccountID    int
	RefundCents     int64
	UserCouponID    int
	ChannelRefundNo string
	Reason          string
	OperatorAdminID int
	RefundNotifyRaw map[string]any
}

// OrderRefundListFilter 描述管理后台分页查询退款记录的过滤条件。
type OrderRefundListFilter struct {
	UserID   *int
	OrderNo  string
	RefundNo string
	Status   *int
	Offset   int
	Limit    int
}

// OrderRefundProvider 封装 order_refunds 表的退款单创建、状态更新与分页查询能力。
type OrderRefundProvider struct {
	client *ent.Client
}

// NewOrderRefundProvider 基于产品子库 Ent 客户端构造订单退款单 Provider。
func NewOrderRefundProvider(client *ent.Client) *OrderRefundProvider {
	return &OrderRefundProvider{client: client}
}

// Create 新增一条处于处理中（status=1）的退款单记录（数据库部分唯一索引防同一订单并发重退）。
func (p *OrderRefundProvider) Create(ctx context.Context, input OrderRefundCreateInput) (*ent.OrderRefund, error) {
	raw := input.RefundNotifyRaw
	if raw == nil {
		raw = map[string]any{}
	}
	return p.client.OrderRefund.Create().
		SetRefundNo(input.RefundNo).
		SetOrderID(input.OrderID).
		SetOrderNo(input.OrderNo).
		SetUserID(input.UserID).
		SetPayChannel(input.PayChannel).
		SetPayAccountID(input.PayAccountID).
		SetRefundCents(input.RefundCents).
		SetUserCouponID(input.UserCouponID).
		SetStatus(sharedmodel.OrderRefundStatusProcessing).
		SetChannelRefundNo(input.ChannelRefundNo).
		SetReason(input.Reason).
		SetOperatorAdminID(input.OperatorAdminID).
		SetRefundNotifyRaw(raw).
		Save(ctx)
}

// GetByRefundNo 按退款单号查询单条退款记录。
func (p *OrderRefundProvider) GetByRefundNo(ctx context.Context, refundNo string) (*ent.OrderRefund, error) {
	return p.client.OrderRefund.Query().
		Where(orderrefund.RefundNoEQ(refundNo)).
		Only(ctx)
}

// GetByOrderNo 按原订单号查询最新一条退款记录。
func (p *OrderRefundProvider) GetByOrderNo(ctx context.Context, orderNo string) (*ent.OrderRefund, error) {
	return p.client.OrderRefund.Query().
		Where(orderrefund.OrderNoEQ(orderNo)).
		Order(ent.Desc(orderrefund.FieldID)).
		First(ctx)
}

// List 按多维条件分页查询订单退款记录。
func (p *OrderRefundProvider) List(ctx context.Context, filter OrderRefundListFilter) ([]*ent.OrderRefund, int, error) {
	query := p.client.OrderRefund.Query()
	if filter.UserID != nil && *filter.UserID > 0 {
		query = query.Where(orderrefund.UserIDEQ(*filter.UserID))
	}
	if kw := strings.TrimSpace(filter.OrderNo); kw != "" {
		query = query.Where(orderrefund.OrderNoEQ(kw))
	}
	if kw := strings.TrimSpace(filter.RefundNo); kw != "" {
		query = query.Where(orderrefund.RefundNoEQ(kw))
	}
	if filter.Status != nil && *filter.Status > 0 {
		query = query.Where(orderrefund.StatusEQ(*filter.Status))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.
		Order(ent.Desc(orderrefund.FieldID)).
		Offset(filter.Offset).
		Limit(filter.Limit).
		All(ctx)
	return items, total, err
}

// MarkFailed 当第三方网关明确拒绝退款时将处理中退款单标记为失败（status=3），自动释放部分唯一索引允许再次重试。
func (p *OrderRefundProvider) MarkFailed(ctx context.Context, refundNo, reason string, now time.Time) (int, error) {
	builder := p.client.OrderRefund.Update().
		Where(
			orderrefund.RefundNoEQ(strings.TrimSpace(refundNo)),
			orderrefund.StatusEQ(sharedmodel.OrderRefundStatusProcessing),
		).
		SetStatus(sharedmodel.OrderRefundStatusFailed).
		SetUpdatedAt(now)
	if trimmed := strings.TrimSpace(reason); trimmed != "" {
		builder.SetReason(trimmed)
	}
	return builder.Save(ctx)
}

// MarkSucceeded 在退款异步回收队列完成退券与会员回收后，将退款单状态更新为已完成（status=2）。
func (p *OrderRefundProvider) MarkSucceeded(ctx context.Context, refundNo string, now time.Time) (int, error) {
	return p.client.OrderRefund.Update().
		Where(
			orderrefund.RefundNoEQ(refundNo),
			orderrefund.StatusEQ(sharedmodel.OrderRefundStatusProcessing),
		).
		SetStatus(sharedmodel.OrderRefundStatusSucceeded).
		SetRefundedAt(now).
		SetUpdatedAt(now).
		Save(ctx)
}

// UpdateChannelResult 在收到第三方退款同步/异步确认后回填渠道退款流水号与原始报文。
func (p *OrderRefundProvider) UpdateChannelResult(ctx context.Context, refundNo, channelRefundNo string, raw map[string]any, now time.Time) error {
	builder := p.client.OrderRefund.Update().
		Where(orderrefund.RefundNoEQ(strings.TrimSpace(refundNo))).
		SetUpdatedAt(now)
	if strings.TrimSpace(channelRefundNo) != "" {
		builder.SetChannelRefundNo(strings.TrimSpace(channelRefundNo))
	}
	if len(raw) > 0 {
		builder.SetRefundNotifyRaw(raw)
	}
	_, err := builder.Save(ctx)
	return err
}

// ListProcessingBetween 查询创建时间落在指定窗口内且仍处于处理中（status=1）的三方渠道退款单，供 Worker 对账轮询（防止历史卡单挤占名额）。
func (p *OrderRefundProvider) ListProcessingBetween(ctx context.Context, minCreatedAt, maxCreatedAt time.Time, limit int) ([]*ent.OrderRefund, error) {
	if limit <= 0 {
		limit = 50
	}
	return p.client.OrderRefund.Query().
		Where(
			orderrefund.StatusEQ(sharedmodel.OrderRefundStatusProcessing),
			orderrefund.PayChannelNEQ(sharedmodel.PayChannelCoupon),
			orderrefund.CreatedAtGTE(minCreatedAt),
			orderrefund.CreatedAtLTE(maxCreatedAt),
		).
		Order(ent.Asc(orderrefund.FieldID)).
		Limit(limit).
		All(ctx)
}
