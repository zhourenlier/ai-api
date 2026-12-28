package order

import (
	"context"

	"project.com/data/product/ent"
	"project.com/data/product/ent/orderextra"
)

// OrderExtraCreateInput 描述支付转正时写入 order_extras 归因环境与原始支付报文表所需的全部字段。
type OrderExtraCreateInput struct {
	OrderID      int
	OrderNo      string
	SourceID     int
	DeviceCode   string
	DeviceOS     int
	ClientIP     string
	UserAgent    string
	PayNotifyRaw map[string]any
}

// OrderExtraProvider 封装 order_extras 表的 1:1 写入与按订单查询能力（仅存已支付正式单，零孤儿）。
type OrderExtraProvider struct {
	client *ent.Client
}

// NewOrderExtraProvider 基于产品子库 Ent 客户端构造订单归因扩展 Provider。
func NewOrderExtraProvider(client *ent.Client) *OrderExtraProvider {
	return &OrderExtraProvider{client: client}
}

// Create 在正式订单入库同一事务内写入对应的归因环境与支付原始报文记录。
func (p *OrderExtraProvider) Create(ctx context.Context, input OrderExtraCreateInput) (*ent.OrderExtra, error) {
	raw := input.PayNotifyRaw
	if raw == nil {
		raw = map[string]any{}
	}
	return p.client.OrderExtra.Create().
		SetOrderID(input.OrderID).
		SetOrderNo(input.OrderNo).
		SetSourceID(input.SourceID).
		SetDeviceCode(input.DeviceCode).
		SetDeviceOs(input.DeviceOS).
		SetClientIP(input.ClientIP).
		SetUserAgent(input.UserAgent).
		SetPayNotifyRaw(raw).
		Save(ctx)
}

// GetByOrderID 按正式订单主键 ID 查询对应的归因环境与支付原始报文。
func (p *OrderExtraProvider) GetByOrderID(ctx context.Context, orderID int) (*ent.OrderExtra, error) {
	return p.client.OrderExtra.Query().
		Where(orderextra.OrderIDEQ(orderID)).
		Only(ctx)
}

// GetByOrderNo 按正式订单号查询对应的归因环境与支付原始报文。
func (p *OrderExtraProvider) GetByOrderNo(ctx context.Context, orderNo string) (*ent.OrderExtra, error) {
	return p.client.OrderExtra.Query().
		Where(orderextra.OrderNoEQ(orderNo)).
		Only(ctx)
}
