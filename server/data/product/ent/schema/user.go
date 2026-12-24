// Package schema 定义所有产品子库共享的公共 Ent 数据表模型。
package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// User 定义单个产品子库中的 C 端用户表模型。
type User struct{ ent.Schema }

// Fields 定义 users 表的字段与唯一约束，密码哈希标记为敏感字段；注销时清空密码与唯一联系字段并改写占位用户名。
func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("username").NotEmpty().MaxLen(64).Unique(),
		field.String("nickname").NotEmpty().MaxLen(64),
		field.String("avatar").Default("").MaxLen(255),
		field.String("phone").Optional().Nillable().MaxLen(32).Unique(),
		field.String("email").Optional().Nillable().MaxLen(128).Unique(),
		field.String("password_hash").Default("").Sensitive(),
		field.Int("register_way").Default(sharedmodel.UserRegisterWayUnknown).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("remark").Optional().Nillable().MaxLen(600),
		field.Time("last_login_at").Optional().Nillable(),
		field.Int("status").Default(sharedmodel.UserStatusEnabled).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.JSON("params", map[string]any{}).Optional().SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.Time("cancelled_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按状态与创建时间查询用户的索引。
func (User) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status"),
		index.Fields("created_at"),
	}
}
