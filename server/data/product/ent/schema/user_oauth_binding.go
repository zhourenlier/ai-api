package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// UserOAuthBinding 定义单个产品子库中的 C 端用户第三方平台身份绑定模型，支持同主体多端互通与各端独立保留 open_id。
type UserOAuthBinding struct{ ent.Schema }

// Fields 定义 user_oauth_bindings 表的用户、平台、形态、主体、应用与三方身份标识字段。
func (UserOAuthBinding) Fields() []ent.Field {
	return []ent.Field{
		field.Int("user_id"),
		field.Int("provider").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("app_type").Default(sharedmodel.OAuthAppTypeWeb).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("subject_id").Default(0),
		field.Int("oauth_app_id").Default(0),
		field.String("app_id").NotEmpty().MaxLen(128),
		field.String("open_id").NotEmpty().MaxLen(191),
		field.String("union_id").Optional().Nillable().MaxLen(191),
		field.String("nickname").Default("").MaxLen(128),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义应用内 open_id 唯一、用户单应用唯一以及同主体 UnionID 归并查询复合索引。
func (UserOAuthBinding) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("provider", "oauth_app_id", "open_id").Unique(),
		index.Fields("user_id", "provider", "oauth_app_id").Unique(),
		index.Fields("provider", "subject_id", "union_id"),
		index.Fields("user_id", "provider"),
	}
}
