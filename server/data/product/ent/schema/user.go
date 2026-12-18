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

// Fields 定义 users 表的字段与唯一约束，密码哈希标记为敏感字段。
func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("username").NotEmpty().Unique().Immutable(),
		field.String("nickname").NotEmpty(),
		field.String("phone").Optional().Nillable().Unique(),
		field.String("password_hash").NotEmpty().Sensitive(),
		field.Int("status").Default(sharedmodel.UserStatusEnabled).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按状态查询用户的索引。
func (User) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status"),
	}
}
