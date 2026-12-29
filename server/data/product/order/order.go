package order

import (
	"context"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	entorder "project.com/data/product/ent/order"
	"project.com/data/product/ent/predicate"
	sharedmodel "project.com/model"
)

// OrderCreateInput 描述从临时订单支付转正写入 orders 正式订单主表所需的全部字段。
type OrderCreateInput struct {
	OrderNo            string
	BizOrderNo         string
	SourceClient       string
	UserID             int
	PlanID             int
	PlanType           int
	PlanName           string
	PlanSnapshot       sharedmodel.OrderPlanSnapshot
	Currency           string
	IsCustomPrice      bool
	PlanPriceCents     int64
	OrderAmountCents   int64
	DiscountCents      int64
	PaidCents          int64
	UserCouponID       int
	CouponID           int
	PayChannel         int
	PayAccountID       int
	PayMchID           string
	ChannelTradeNo     string
	ChannelOutTradeNo  string
	DuplicateOfOrderNo string
	NotifyURL          string
	Params             map[string]any
	OrderCreatedAt     time.Time
	PaidAt             time.Time
}

// OrderListFilter 描述管理后台或 C 端分页查询正式订单列表的过滤条件。
type OrderListFilter struct {
	UserID             *int
	OrderNo            string
	BizOrderNo         string
	ChannelOutTradeNo  string
	PayMchID           string
	DuplicateOfOrderNo string
	OnlyDuplicate      bool
	PlanID             *int
	PayStatus          *int
	FulfillStatus      *int
	PayChannel         *int
	Offset             int
	Limit              int
}

// OrderProvider 封装 orders 正式订单主表的创建、检索、履约/退款状态更新与动态 params 增量合并能力。
type OrderProvider struct {
	client *ent.Client
}

// NewOrderProvider 基于产品子库 Ent 客户端构造正式订单 Provider。
func NewOrderProvider(client *ent.Client) *OrderProvider {
	return &OrderProvider{client: client}
}

// Create 写入一条已支付正式订单主记录（初始 pay_status=已支付，fulfill_status=待履约）。
func (p *OrderProvider) Create(ctx context.Context, input OrderCreateInput) (*ent.Order, error) {
	params := input.Params
	if params == nil {
		params = map[string]any{}
	}
	return p.client.Order.Create().
		SetOrderNo(input.OrderNo).
		SetBizOrderNo(input.BizOrderNo).
		SetSourceClient(input.SourceClient).
		SetUserID(input.UserID).
		SetPlanID(input.PlanID).
		SetPlanType(input.PlanType).
		SetPlanName(input.PlanName).
		SetPlanSnapshot(input.PlanSnapshot).
		SetCurrency(input.Currency).
		SetIsCustomPrice(input.IsCustomPrice).
		SetPlanPriceCents(input.PlanPriceCents).
		SetOrderAmountCents(input.OrderAmountCents).
		SetDiscountCents(input.DiscountCents).
		SetPaidCents(input.PaidCents).
		SetRefundedCents(0).
		SetUserCouponID(input.UserCouponID).
		SetCouponID(input.CouponID).
		SetPayChannel(input.PayChannel).
		SetPayAccountID(input.PayAccountID).
		SetPayMchID(strings.TrimSpace(input.PayMchID)).
		SetChannelTradeNo(strings.TrimSpace(input.ChannelTradeNo)).
		SetChannelOutTradeNo(strings.TrimSpace(input.ChannelOutTradeNo)).
		SetDuplicateOfOrderNo(strings.TrimSpace(input.DuplicateOfOrderNo)).
		SetPayStatus(sharedmodel.OrderPayStatusPaid).
		SetFulfillStatus(sharedmodel.OrderFulfillStatusPending).
		SetNotifyURL(input.NotifyURL).
		SetParams(params).
		SetOrderCreatedAt(input.OrderCreatedAt).
		SetPaidAt(input.PaidAt).
		Save(ctx)
}

// GetByID 按主键 ID 查询单条正式订单。
func (p *OrderProvider) GetByID(ctx context.Context, id int) (*ent.Order, error) {
	return p.client.Order.Get(ctx, id)
}

// GetByIDForUpdate 在退款确认事务内加行锁按主键 ID 查询正式订单。
func (p *OrderProvider) GetByIDForUpdate(ctx context.Context, id int) (*ent.Order, error) {
	return p.client.Order.Query().
		Where(
			entorder.IDEQ(id),
			predicate.Order(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
}

// GetByOrderNo 按全局唯一订单号查询单条正式订单。
func (p *OrderProvider) GetByOrderNo(ctx context.Context, orderNo string) (*ent.Order, error) {
	return p.client.Order.Query().
		Where(entorder.OrderNoEQ(orderNo)).
		Only(ctx)
}

// GetByOrderNoForUpdate 在重复付款建单事务内加行级排他锁查询原正式订单，串行化同一订单的并发通知。
func (p *OrderProvider) GetByOrderNoForUpdate(ctx context.Context, orderNo string) (*ent.Order, error) {
	return p.client.Order.Query().
		Where(
			entorder.OrderNoEQ(orderNo),
			predicate.Order(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
}

// GetByChannelTradeNo 按支付渠道与渠道交易流水号精确查询已入账正式订单（依赖 uq_orders_channel_trade 唯一索引实现 O(1) 幂等）。
func (p *OrderProvider) GetByChannelTradeNo(ctx context.Context, payChannel int, channelTradeNo string) (*ent.Order, error) {
	return p.client.Order.Query().
		Where(
			entorder.PayChannelEQ(payChannel),
			entorder.ChannelTradeNoEQ(strings.TrimSpace(channelTradeNo)),
		).
		Only(ctx)
}

// ListByDuplicateOf 查询由指定原订单号衍生的全部重复付款正式订单。
func (p *OrderProvider) ListByDuplicateOf(ctx context.Context, sourceOrderNo string) ([]*ent.Order, error) {
	return p.client.Order.Query().
		Where(entorder.DuplicateOfOrderNoEQ(strings.TrimSpace(sourceOrderNo))).
		Order(ent.Asc(entorder.FieldID)).
		All(ctx)
}

// GetByClientAndBizOrderNo 按子系统标识与外部业务单号查询已支付正式订单（防止子系统重复建单）。
func (p *OrderProvider) GetByClientAndBizOrderNo(ctx context.Context, sourceClient, bizOrderNo string) (*ent.Order, error) {
	return p.client.Order.Query().
		Where(
			entorder.SourceClientEQ(sourceClient),
			entorder.BizOrderNoEQ(bizOrderNo),
		).
		Only(ctx)
}

// List 按多维条件分页查询正式订单列表（纯单表查询 0 JOIN）。
func (p *OrderProvider) List(ctx context.Context, filter OrderListFilter) ([]*ent.Order, int, error) {
	query := p.client.Order.Query()
	if filter.UserID != nil && *filter.UserID > 0 {
		query = query.Where(entorder.UserIDEQ(*filter.UserID))
	}
	if kw := strings.TrimSpace(filter.OrderNo); kw != "" {
		query = query.Where(entorder.OrderNoEQ(kw))
	}
	if kw := strings.TrimSpace(filter.BizOrderNo); kw != "" {
		query = query.Where(entorder.BizOrderNoEQ(kw))
	}
	if kw := strings.TrimSpace(filter.ChannelOutTradeNo); kw != "" {
		query = query.Where(entorder.ChannelOutTradeNoEQ(kw))
	}
	if kw := strings.TrimSpace(filter.PayMchID); kw != "" {
		query = query.Where(entorder.PayMchIDEQ(kw))
	}
	if kw := strings.TrimSpace(filter.DuplicateOfOrderNo); kw != "" {
		query = query.Where(entorder.DuplicateOfOrderNoEQ(kw))
	}
	if filter.OnlyDuplicate {
		query = query.Where(entorder.DuplicateOfOrderNoNEQ(""))
	}
	if filter.PlanID != nil && *filter.PlanID > 0 {
		query = query.Where(entorder.PlanIDEQ(*filter.PlanID))
	}
	if filter.PayStatus != nil && *filter.PayStatus > 0 {
		query = query.Where(entorder.PayStatusEQ(*filter.PayStatus))
	}
	if filter.FulfillStatus != nil && *filter.FulfillStatus > 0 {
		query = query.Where(entorder.FulfillStatusEQ(*filter.FulfillStatus))
	}
	if filter.PayChannel != nil && *filter.PayChannel > 0 {
		query = query.Where(entorder.PayChannelEQ(*filter.PayChannel))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.
		Order(ent.Desc(entorder.FieldPaidAt), ent.Desc(entorder.FieldID)).
		Offset(filter.Offset).
		Limit(filter.Limit).
		All(ctx)
	return items, total, err
}

// MarkFulfilled 将订单异步队列履约状态标记为已履约完成（fulfill_status=2）。
func (p *OrderProvider) MarkFulfilled(ctx context.Context, orderNo string, fulfilledAt time.Time) (int, error) {
	return p.client.Order.Update().
		Where(
			entorder.OrderNoEQ(orderNo),
			entorder.FulfillStatusIn(sharedmodel.OrderFulfillStatusPending, sharedmodel.OrderFulfillStatusFailed),
		).
		SetFulfillStatus(sharedmodel.OrderFulfillStatusFulfilled).
		SetFulfilledAt(fulfilledAt).
		SetUpdatedAt(fulfilledAt).
		Save(ctx)
}

// MarkRefunding 在两阶段退款受理阶段将已支付订单置为退款处理中（pay_status=2），防止并发重退。
func (p *OrderProvider) MarkRefunding(ctx context.Context, id int, now time.Time) (int, error) {
	return p.client.Order.Update().
		Where(
			entorder.IDEQ(id),
			entorder.PayStatusEQ(sharedmodel.OrderPayStatusPaid),
		).
		SetPayStatus(sharedmodel.OrderPayStatusRefunding).
		SetUpdatedAt(now).
		Save(ctx)
}

// RollbackRefundingToPaid 当第三方网关明确拒绝退款时，将订单从退款中（2）回滚回已支付（1）以允许管理员重试。
func (p *OrderProvider) RollbackRefundingToPaid(ctx context.Context, id int, now time.Time) (int, error) {
	return p.client.Order.Update().
		Where(
			entorder.IDEQ(id),
			entorder.PayStatusEQ(sharedmodel.OrderPayStatusRefunding),
		).
		SetPayStatus(sharedmodel.OrderPayStatusPaid).
		SetUpdatedAt(now).
		Save(ctx)
}

// MarkRefunded 将处于已支付或退款处理中的订单原子推进至已退款（pay_status=3）并记录退款金额与时间。
func (p *OrderProvider) MarkRefunded(ctx context.Context, id int, refundCents int64, refundedAt time.Time) (int, error) {
	return p.client.Order.Update().
		Where(
			entorder.IDEQ(id),
			entorder.PayStatusIn(sharedmodel.OrderPayStatusPaid, sharedmodel.OrderPayStatusRefunding),
		).
		SetPayStatus(sharedmodel.OrderPayStatusRefunded).
		SetRefundedCents(refundCents).
		SetRefundedAt(refundedAt).
		SetUpdatedAt(refundedAt).
		Save(ctx)
}

// MarkFulfillRevoked 在退款异步回收队列完成退券与会员回收后，将履约状态标记为已回收（fulfill_status=3）。
func (p *OrderProvider) MarkFulfillRevoked(ctx context.Context, orderNo string, now time.Time) (int, error) {
	return p.client.Order.Update().
		Where(entorder.OrderNoEQ(orderNo)).
		SetFulfillStatus(sharedmodel.OrderFulfillStatusRevoked).
		SetUpdatedAt(now).
		Save(ctx)
}

// MergeParamsByOrderNo 在行锁下将增量动态扩展数据集（如子系统回调回传 data）安全合并写回 orders.params（限总大小 <= 16KB）。
func (p *OrderProvider) MergeParamsByOrderNo(ctx context.Context, orderNo string, incoming map[string]any, now time.Time) error {
	if len(incoming) == 0 {
		return nil
	}
	row, err := p.client.Order.Query().
		Where(
			entorder.OrderNoEQ(orderNo),
			predicate.Order(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
	if err != nil {
		return err
	}
	merged, err := sharedmodel.MergeOrderParams(row.Params, incoming)
	if err != nil {
		return err
	}
	return p.client.Order.UpdateOneID(row.ID).
		SetParams(merged).
		SetUpdatedAt(now).
		Exec(ctx)
}

// ListStuckPendingFulfill 查询已支付超过指定宽限时间但仍处于待履约态（fulfill_status=1）的滞留订单，供 Worker 自动自愈重推。
func (p *OrderProvider) ListStuckPendingFulfill(ctx context.Context, paidBefore time.Time, limit int) ([]*ent.Order, error) {
	if limit <= 0 {
		limit = 50
	}
	return p.client.Order.Query().
		Where(
			entorder.PayStatusEQ(sharedmodel.OrderPayStatusPaid),
			entorder.FulfillStatusEQ(sharedmodel.OrderFulfillStatusPending),
			entorder.PaidAtLTE(paidBefore),
		).
		Order(ent.Asc(entorder.FieldPaidAt)).
		Limit(limit).
		All(ctx)
}
