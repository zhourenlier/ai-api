package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// UserMembership 定义单个产品子库中的用户实时会员状态表（status=1 永久有效，status=0 结合 expire_at 判定）。
type UserMembership struct{ ent.Schema }

// Fields 定义 user_memberships 表的用户唯一关联、双态状态、数字版本（1~4）、保留等级与有效期字段。
func (UserMembership) Fields() []ent.Field {
	return []ent.Field{
		field.Int("user_id").Positive().Unique(),
		field.Int("status").Default(sharedmodel.MembershipStatusNormal).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("version").Default(sharedmodel.MembershipVersionNone).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("level").Default(0),
		field.Time("started_at").Optional().Nillable(),
		field.Time("version_expire_at").Optional().Nillable(),
		field.Time("expire_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按会员状态、版本与有效期筛选用户的索引。
func (UserMembership) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status", "version", "expire_at"),
	}
}
