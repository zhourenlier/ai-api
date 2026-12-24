package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// OAuthSubject 定义主库中的第三方开放平台开发者主体模型，用于支撑同主体多端 UnionID 互通。
type OAuthSubject struct{ ent.Schema }

// Fields 定义 oauth_subjects 表的核心字段与状态约束。
func (OAuthSubject) Fields() []ent.Field {
	return []ent.Field{
		field.Int("provider").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("name").NotEmpty().MaxLen(100),
		field.Int("status").Default(sharedmodel.OAuthStatusEnabled).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("remark").Default("").MaxLen(500),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义同平台主体名唯一约束及按平台状态筛选的组合索引。
func (OAuthSubject) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("provider", "name").Unique(),
		index.Fields("provider", "status"),
	}
}
