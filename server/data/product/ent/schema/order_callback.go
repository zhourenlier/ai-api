package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// OrderCallback 定义单个产品子库中的订单支付/退款外部回调通知任务表（记录回调状态、失败次数、重试计划与响应数据）。
type OrderCallback struct{ ent.Schema }

// Fields 定义 order_callbacks 表的订单关联、事件类型、目标 URL、请求载荷、响应数据及失败重试状态字段。
func (OrderCallback) Fields() []ent.Field {
	return []ent.Field{
		field.Int("order_id").Positive(),
		field.String("order_no").NotEmpty().MaxLen(40),
		field.String("refund_no").Default("").MaxLen(40),
		field.Int("event_type").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("notify_url").NotEmpty().MaxLen(500),
		field.JSON("payload", map[string]any{}).SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.JSON("response_data", map[string]any{}).Optional().SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.Int("status").Default(sharedmodel.OrderCallbackStatusPending).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("fail_count").Default(0),
		field.Int("max_retries").Default(sharedmodel.OrderCallbackDefaultMaxRetries),
		field.Time("next_retry_at").Optional().Nillable(),
		field.Int("last_http_code").Default(0),
		field.String("last_error").Default("").MaxLen(500),
		field.Time("succeeded_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义幂等事件唯一键及按状态、重试时间、订单检索回调通知任务的索引。
func (OrderCallback) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("order_no", "event_type", "refund_no").Unique(),
		index.Fields("order_id"),
		index.Fields("status", "next_retry_at"),
		index.Fields("created_at"),
	}
}
