package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// TempOrder 定义单个产品子库中的未支付临时订单表（一单一套餐，支付后迁入 orders 并删除，满 3 天自动清理）。
type TempOrder struct{ ent.Schema }

// Fields 定义 temp_orders 表的单号、套餐快照、改价金额、优惠券绑定、动态扩展与 3 天过期时间字段。
func (TempOrder) Fields() []ent.Field {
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
		field.Int64("payable_cents").Default(0),
		field.Int("user_coupon_id").Default(0),
		field.Int("coupon_id").Default(0),
		field.Int("pay_account_id").Default(0),
		field.Int("last_pay_channel").Default(0).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("last_trade_type").Default("").MaxLen(24),
		field.Int("pay_seq").Default(0).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("notify_url").Default("").MaxLen(500),
		field.JSON("params", map[string]any{}).Optional().SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.Int("source_id").Default(0),
		field.String("device_code").Default("").MaxLen(128),
		field.Int("device_os").Default(0).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("client_ip").Default("").MaxLen(64),
		field.String("user_agent").Default("").MaxLen(255),
		field.Time("expire_at"),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按用户与 3 天过期时间扫描临时订单的索引。
func (TempOrder) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "created_at"),
		index.Fields("expire_at"),
	}
}
