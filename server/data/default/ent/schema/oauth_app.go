package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// OAuthApp 定义主库中的全局第三方登录应用账号池模型（核心骨架列 + config JSONB 凭证配置）。
type OAuthApp struct{ ent.Schema }

// Fields 定义 oauth_apps 表的核心检索骨架列与 JSONB 差异配置字段。
func (OAuthApp) Fields() []ent.Field {
	return []ent.Field{
		field.Int("provider").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("app_type").Default(sharedmodel.OAuthAppTypeWeb).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("subject_id").Optional().Nillable(),
		field.String("name").NotEmpty().MaxLen(100).Unique(),
		field.String("app_id").NotEmpty().MaxLen(128),
		field.JSON("config", sharedmodel.OAuthAppConfig{}).SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.Int("status").Default(sharedmodel.OAuthStatusEnabled).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("remark").Default("").MaxLen(500),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义同平台第三方 AppID 唯一索引、主体索引与按平台形态状态检索的复合索引。
func (OAuthApp) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("provider", "app_id").Unique(),
		index.Fields("subject_id"),
		index.Fields("provider", "app_type", "status"),
	}
}
