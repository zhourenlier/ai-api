package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// OutboxEvent 定义主库唯一失败兜底发件箱模型，承接 RabbitMQ 发送与重试投递失败的消息。
type OutboxEvent struct{ ent.Schema }

// Fields 定义 outbox_events 表字段；使用可空整数 product_id 关联产品。
func (OutboxEvent) Fields() []ent.Field {
	return []ent.Field{
		field.String("message_id").NotEmpty(),
		field.String("event_type").NotEmpty(),
		field.Int("product_id").Optional().Nillable(),
		field.String("exchange").Default(""),
		field.String("routing_key").NotEmpty(),
		field.Text("headers").Default("{}"),
		field.Text("body").NotEmpty(),
		field.String("source").NotEmpty(),
		field.Int("status").Default(sharedmodel.OutboxStatusPending).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("attempts").Default(0),
		field.Time("next_retry_at").Default(time.Now),
		field.String("last_error").Default(""),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("sent_at").Optional().Nillable(),
	}
}

// Indexes 定义幂等唯一索引、补发扫描索引、每周清理索引与按产品统计索引。
func (OutboxEvent) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("message_id", "source").Unique(),
		index.Fields("status", "next_retry_at"),
		index.Fields("status", "sent_at"),
		index.Fields("product_id", "status"),
	}
}
