package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// SourceDailyStat 定义单个产品子库中按天、按渠道、按整数事件类型汇总的 PV/UV 统计表模型。
type SourceDailyStat struct{ ent.Schema }

// Fields 定义 source_daily_stats 表字段，stat_date 使用 PostgreSQL DATE 类型，event_type 使用整数枚举。
func (SourceDailyStat) Fields() []ent.Field {
	return []ent.Field{
		field.Time("stat_date").SchemaType(map[string]string{
			dialect.Postgres: "date",
		}),
		field.Int("source_id").Positive(),
		field.Int("event_type").Positive(),
		field.Int64("total_count").Default(0),
		field.Int64("unique_device_count").Default(0),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义日汇总唯一键与按渠道日期范围查询索引。
func (SourceDailyStat) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("stat_date", "source_id", "event_type").Unique(),
		index.Fields("source_id", "stat_date"),
	}
}
