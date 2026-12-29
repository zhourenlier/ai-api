package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// Order 定义单个产品子库中的已支付正式订单主表（一单一套餐，业务与回调 100% 自包含）。
type Order struct{ ent.Schema }

// Fields 定义 orders 表的交易单号、套餐契约快照、金额、支付通道、履约状态与动态扩展 params 字段。
func (Order) Fields() []ent.Field {
	return []ent.Field{
		field.String("order_no").NotEmpty().MaxLen(40).Unique(),
		field.String("biz_order_no").Default("").MaxLen(64),
		field.String("source_client").Default("").MaxLen(64),
		field.Int("user_id").Positive(),
		field.Int("plan_id").Positive(),
		field.Int("plan_type").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("plan_name").NotEmpty().MaxLen(100),
		field.JSON("plan_snapshot", sharedmodel.OrderPlanSnapshot{}).SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.String("currency").Default(sharedmodel.PlanDefaultCurrency).MaxLen(8),
		field.Bool("is_custom_price").Default(false),
		field.Int64("plan_price_cents").Default(0),
		field.Int64("order_amount_cents").Default(0),
		field.Int64("discount_cents").Default(0),
		field.Int64("paid_cents").Default(0),
		field.Int64("refunded_cents").Default(0),
		field.Int("user_coupon_id").Default(0),
		field.Int("coupon_id").Default(0),
		field.Int("pay_channel").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("pay_account_id").Default(0),
		field.String("pay_mch_id").Default("").MaxLen(64),
		field.String("channel_trade_no").Default("").MaxLen(128),
		field.String("channel_out_trade_no").Default("").MaxLen(64),
		field.String("duplicate_of_order_no").Default("").MaxLen(40),
		field.Int("pay_status").Default(sharedmodel.OrderPayStatusPaid).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("fulfill_status").Default(sharedmodel.OrderFulfillStatusPending).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("notify_url").Default("").MaxLen(500),
		field.JSON("params", map[string]any{}).Optional().SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.Time("order_created_at"),
		field.Time("paid_at"),
		field.Time("fulfilled_at").Optional().Nillable(),
		field.Time("refunded_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按用户、套餐及支付履约状态分页检索正式订单的复合索引。
func (Order) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "paid_at"),
		index.Fields("plan_id", "paid_at"),
		index.Fields("pay_status", "fulfill_status", "paid_at"),
	}
}
