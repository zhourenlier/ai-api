package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// OrderExtra 定义已支付正式订单专属的归因环境与三方支付原始报文冷数据表（与 orders 严格 1:1 绑定，零未付孤儿数据）。
type OrderExtra struct{ ent.Schema }

// Fields 定义 order_extras 表的订单唯一关联、整数渠道 source_id、设备指纹与支付原始报文留档字段。
func (OrderExtra) Fields() []ent.Field {
	return []ent.Field{
		field.Int("order_id").Positive().Unique(),
		field.String("order_no").NotEmpty().MaxLen(40).Unique(),
		field.Int("source_id").Default(0),
		field.String("device_code").Default("").MaxLen(128),
		field.Int("device_os").Default(0).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("client_ip").Default("").MaxLen(64),
		field.String("user_agent").Default("").MaxLen(255),
		field.JSON("pay_notify_raw", map[string]any{}).Optional().SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按推广渠道 source_id 统计订单转化的索引。
func (OrderExtra) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("source_id", "created_at"),
	}
}
