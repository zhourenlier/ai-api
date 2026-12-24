package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// UserOperationLog 定义单个产品子库中的用户操作与注销备份日志表（只追加不修改）。
type UserOperationLog struct{ ent.Schema }

// Fields 定义 user_operation_logs 表字段，记录变更前后快照或注销整行备份（严禁写入密码与哈希）。
func (UserOperationLog) Fields() []ent.Field {
	return []ent.Field{
		field.Int("user_id").Positive(),
		field.Int("type").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("operator_type").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("operator_id").Positive(),
		field.JSON("params", map[string]any{}).Optional().SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.String("ip").Optional().Nillable().MaxLen(64),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

// Indexes 定义按用户 ID 与日志 ID 游标分页查询的复合索引。
func (UserOperationLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "id"),
	}
}
