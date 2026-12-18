package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// SourceEventLog 定义单个产品子库中的设备事件明细日志表模型，支持按设备码追踪完整转化轨迹与操作系统平台分布。
type SourceEventLog struct{ ent.Schema }

// Fields 定义 source_event_logs 表字段，event_type 与 os 统一使用整数枚举。
func (SourceEventLog) Fields() []ent.Field {
	return []ent.Field{
		field.Int("source_id").Positive(),
		field.Int("event_type").Positive(),
		field.Int("os").Default(0).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("device_code").NotEmpty().MaxLen(120),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按设备码查轨迹、按渠道事件筛选明细、当日设备 UV 判重复合索引及供 3 个月清理使用的 BRIN 索引。
func (SourceEventLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("device_code", "created_at"),
		index.Fields("source_id", "event_type", "created_at"),
		index.Fields("source_id", "event_type", "device_code", "created_at"),
		index.Fields("created_at").Annotations(entsql.IndexType("BRIN")),
	}
}
