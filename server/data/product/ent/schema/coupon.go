package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// Coupon 定义单个产品子库中的优惠券模板与统计表模型（支持软删除与多维套餐适用范围）。
type Coupon struct{ ent.Schema }

// Fields 定义 coupons 表的优惠规则、领取时效、有效期模式、库存计数与软删除字段。
func (Coupon) Fields() []ent.Field {
	return []ent.Field{
		field.String("code").NotEmpty().MaxLen(64),
		field.String("name").NotEmpty().MaxLen(100),
		field.Bool("is_public").Default(true),
		field.Int("scope_type").Default(sharedmodel.CouponScopeAll).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.JSON("plan_types", []int{}).Default([]int{}).SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.JSON("plan_ids", []int{}).Default([]int{}).SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.Int("discount_type").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int64("discount_value").Default(0),
		field.Int64("min_amount_cents").Default(0),
		field.Time("claim_start_at").Optional().Nillable(),
		field.Time("claim_end_at").Optional().Nillable(),
		field.Int("expire_type").Default(sharedmodel.CouponExpireTypeDays).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("expire_days").Default(0),
		field.Time("expire_at").Optional().Nillable(),
		field.Int("total_count").Default(0),
		field.Int("per_user_limit").Default(1),
		field.Int("claimed_count").Default(0),
		field.Int("claimed_user_count").Default(0),
		field.Int("used_count").Default(0),
		field.Int("used_user_count").Default(0),
		field.Int("status").Default(sharedmodel.CouponStatusEnabled).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("remark").Default("").MaxLen(255),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
		field.Time("deleted_at").Optional().Nillable(),
	}
}

// Indexes 定义按公开状态与软删除过滤优惠券的基础索引（部分唯一索引由 Atlas SQL 迁移精确维护）。
func (Coupon) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status", "is_public"),
		index.Fields("deleted_at"),
	}
}
