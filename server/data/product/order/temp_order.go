// Package order 封装单个产品子库中临时订单、正式订单、归因扩展、退款单及外部回调通知任务的数据访问能力。
package order

import (
	"context"
	stdsql "database/sql"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/predicate"
	"project.com/data/product/ent/temporder"
	sharedmodel "project.com/model"
)

// TempOrderCreateInput 描述创建单套餐未支付临时订单所需的全部持久化字段。
type TempOrderCreateInput struct {
	OrderNo          string
	BizOrderNo       string
	SourceClient     string
	UserID           int
	PlanID           int
	PlanType         int
	PlanName         string
	PlanSnapshot     sharedmodel.OrderPlanSnapshot
	Currency         string
	IsCustomPrice    bool
	PlanPriceCents   int64
	OrderAmountCents int64
	DiscountCents    int64
	PayableCents     int64
	UserCouponID     int
	CouponID         int
	NotifyURL        string
	Params           map[string]any
	SourceID         int
	DeviceCode       string
	DeviceOS         int
	ClientIP         string
	UserAgent        string
	ExpireAt         time.Time
}

// TempOrderListFilter 描述分页检索未支付临时订单的过滤条件。
type TempOrderListFilter struct {
	UserID  *int
	OrderNo string
	PlanID  *int
	Offset  int
	Limit   int
}

// ExpiredTempOrderBatchItem 描述单批待清理过期临时单的核心主键与绑券信息。
type ExpiredTempOrderBatchItem struct {
	ID           int
	OrderNo      string
	UserCouponID int
}

// TempOrderProvider 封装 temp_orders 表的创建、行锁查询、迁出删除与 3 天过期分批清理能力。
type TempOrderProvider struct {
	client *ent.Client
	sqlDB  *stdsql.DB
}

// NewTempOrderProvider 基于产品子库 Ent 客户端与连接池构造临时订单 Provider。
func NewTempOrderProvider(client *ent.Client, sqlDB *stdsql.DB) *TempOrderProvider {
	return &TempOrderProvider{client: client, sqlDB: sqlDB}
}

// Create 新增一条未支付临时订单记录（仅写 temp_orders 单表，不提前写 order_extras）。
func (p *TempOrderProvider) Create(ctx context.Context, input TempOrderCreateInput) (*ent.TempOrder, error) {
	params := input.Params
	if params == nil {
		params = map[string]any{}
	}
	return p.client.TempOrder.Create().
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
		SetPayableCents(input.PayableCents).
		SetUserCouponID(input.UserCouponID).
		SetCouponID(input.CouponID).
		SetNotifyURL(input.NotifyURL).
		SetParams(params).
		SetSourceID(input.SourceID).
		SetDeviceCode(input.DeviceCode).
		SetDeviceOs(input.DeviceOS).
		SetClientIP(input.ClientIP).
		SetUserAgent(input.UserAgent).
		SetExpireAt(input.ExpireAt).
		Save(ctx)
}

// GetByID 按主键 ID 查询单条未支付临时订单。
func (p *TempOrderProvider) GetByID(ctx context.Context, id int) (*ent.TempOrder, error) {
	return p.client.TempOrder.Get(ctx, id)
}

// GetByOrderNo 按全局唯一订单号查询单条未支付临时订单。
func (p *TempOrderProvider) GetByOrderNo(ctx context.Context, orderNo string) (*ent.TempOrder, error) {
	return p.client.TempOrder.Query().
		Where(temporder.OrderNoEQ(orderNo)).
		Only(ctx)
}

// GetByOrderNoForUpdate 在支付确认事务内加行级排他锁查询临时订单，防止并发重复支付或与 3 天清理产生竞态。
func (p *TempOrderProvider) GetByOrderNoForUpdate(ctx context.Context, orderNo string) (*ent.TempOrder, error) {
	return p.client.TempOrder.Query().
		Where(
			temporder.OrderNoEQ(orderNo),
			predicate.TempOrder(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
}

// UpdatePayAttempt 持久化记录临时订单最近一次拉起第三方支付的收单账号、渠道、端形态与重拉序号（pay_seq）。
func (p *TempOrderProvider) UpdatePayAttempt(ctx context.Context, orderNo string, payAccountID, payChannel int, tradeType string, paySeq int) error {
	_, err := p.client.TempOrder.Update().
		Where(temporder.OrderNoEQ(strings.TrimSpace(orderNo))).
		SetPayAccountID(payAccountID).
		SetLastPayChannel(payChannel).
		SetLastTradeType(strings.TrimSpace(tradeType)).
		SetPaySeq(paySeq).
		SetUpdatedAt(time.Now().UTC()).
		Save(ctx)
	return err
}

// GetByClientAndBizOrderNo 按子系统标识与外部业务单号查重（支撑业务子系统幂等创建收款单）。
func (p *TempOrderProvider) GetByClientAndBizOrderNo(ctx context.Context, sourceClient, bizOrderNo string) (*ent.TempOrder, error) {
	return p.client.TempOrder.Query().
		Where(
			temporder.SourceClientEQ(sourceClient),
			temporder.BizOrderNoEQ(bizOrderNo),
		).
		Only(ctx)
}

// List 按用户、订单号与套餐分页查询未支付临时订单列表。
func (p *TempOrderProvider) List(ctx context.Context, filter TempOrderListFilter) ([]*ent.TempOrder, int, error) {
	query := p.client.TempOrder.Query()
	if filter.UserID != nil && *filter.UserID > 0 {
		query = query.Where(temporder.UserIDEQ(*filter.UserID))
	}
	if kw := strings.TrimSpace(filter.OrderNo); kw != "" {
		query = query.Where(temporder.OrderNoEQ(kw))
	}
	if filter.PlanID != nil && *filter.PlanID > 0 {
		query = query.Where(temporder.PlanIDEQ(*filter.PlanID))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.
		Order(ent.Desc(temporder.FieldID)).
		Offset(filter.Offset).
		Limit(filter.Limit).
		All(ctx)
	return items, total, err
}

// DeleteByID 在支付成功迁移至正式订单表后，于同一事务内物理删除原临时订单行。
func (p *TempOrderProvider) DeleteByID(ctx context.Context, id int) error {
	return p.client.TempOrder.DeleteOneID(id).Exec(ctx)
}

// LockExpiredBatch 在清理事务内按 FOR UPDATE SKIP LOCKED 锁定一批满 3 天未支付的临时订单。
func (p *TempOrderProvider) LockExpiredBatch(ctx context.Context, cutoff time.Time, limit int) ([]ExpiredTempOrderBatchItem, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := p.client.TempOrder.Query().
		Where(
			temporder.ExpireAtLTE(cutoff),
			predicate.TempOrder(func(s *sql.Selector) { s.ForUpdate(sql.WithLockAction(sql.SkipLocked)) }),
		).
		Order(ent.Asc(temporder.FieldExpireAt), ent.Asc(temporder.FieldID)).
		Limit(limit).
		All(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]ExpiredTempOrderBatchItem, 0, len(rows))
	for _, row := range rows {
		result = append(result, ExpiredTempOrderBatchItem{
			ID:           row.ID,
			OrderNo:      row.OrderNo,
			UserCouponID: row.UserCouponID,
		})
	}
	return result, nil
}

// DeleteByIDs 批量物理删除指定主键列表的过期临时订单。
func (p *TempOrderProvider) DeleteByIDs(ctx context.Context, ids []int) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	return p.client.TempOrder.Delete().Where(temporder.IDIn(ids...)).Exec(ctx)
}
