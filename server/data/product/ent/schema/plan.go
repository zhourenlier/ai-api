package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// Plan 定义单个产品子库中的多类型套餐表模型（支持会员套餐、积分套餐及后续扩展，软删除保留物理行）。
type Plan struct{ ent.Schema }

// Fields 定义 plans 表的公共字段、支付公共扩展 JSONB、类型专属权益 JSONB、扩展参数与软删除时间戳。
func (Plan) Fields() []ent.Field {
	return []ent.Field{
		field.Int("plan_type").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("code").NotEmpty().MaxLen(64),
		field.String("name").NotEmpty().MaxLen(100),
		field.String("subtitle").Default("").MaxLen(255),
		field.String("badge").Default("").MaxLen(32),
		field.String("currency").Default(sharedmodel.PlanDefaultCurrency).MaxLen(8),
		field.Int64("price_cents").Default(0),
		field.Int64("original_price_cents").Default(0),
		field.Bool("allow_custom_price").Default(false),
		field.Int("status").Default(sharedmodel.PlanStatusEnabled).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("sort_order").Default(sharedmodel.PlanDefaultSortOrder),
		field.JSON("payment_config", sharedmodel.PlanPaymentConfig{}).SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.JSON("plan_info", map[string]any{}).SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.JSON("params", map[string]any{}).Optional().SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.String("remark").Default("").MaxLen(500),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
		field.Time("deleted_at").Optional().Nillable(),
	}
}

// Indexes 定义按类型、状态、排序及软删除状态检索套餐的常规索引（JSONB 部分二级索引由 Atlas SQL 迁移精确维护）。
func (Plan) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("plan_type", "status", "sort_order"),
		index.Fields("deleted_at"),
	}
}
