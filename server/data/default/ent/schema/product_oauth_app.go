package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// ProductOAuthApp 定义主库中产品选用第三方应用账号的授权映射模型，支持单产品挂载多端与矩阵多小程序。
type ProductOAuthApp struct{ ent.Schema }

// Fields 定义 product_oauth_apps 表的产品、平台、形态、应用引用及默认路由标记字段。
func (ProductOAuthApp) Fields() []ent.Field {
	return []ent.Field{
		field.Int("product_id"),
		field.Int("provider").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("app_type").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("oauth_app_id"),
		field.Bool("is_default").Default(true),
		field.Bool("enabled").Default(true),
		field.Int("updated_by").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义单产品对单个应用的唯一映射、按产品平台形态选路索引及应用反查索引。
func (ProductOAuthApp) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("product_id", "oauth_app_id").Unique(),
		index.Fields("product_id", "provider", "app_type", "enabled"),
		index.Fields("oauth_app_id"),
	}
}
