package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// ProcessedMessage 定义单个产品子库内的消息消费幂等表，与业务处理在同一事务中提交。
type ProcessedMessage struct{ ent.Schema }

// Fields 定义产品库 processed_messages 表字段。
func (ProcessedMessage) Fields() []ent.Field {
	return []ent.Field{
		field.String("consumer").NotEmpty(),
		field.String("message_id").NotEmpty(),
		field.Time("processed_at").Default(time.Now).Immutable(),
	}
}

// Indexes 定义消费者与消息 ID 联合唯一索引及 30 天保留期清理时间索引。
func (ProcessedMessage) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("consumer", "message_id").Unique(),
		index.Fields("processed_at"),
	}
}
