package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
)

// Setting 定义单个产品子库中的产品级键值配置表（如 auth 注册与登录开关、设备上限）。
type Setting struct{ ent.Schema }

// Fields 定义 settings 表字段，使用字符串键作为主键、jsonb 存储强类型配置体。
func (Setting) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").StorageKey("key").MaxLen(64).NotEmpty().Immutable(),
		field.JSON("value", map[string]any{}).SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.Int("updated_by").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}
