package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// CouponUsage 定义单个产品子库中的优惠券核销与退款退回记录表模型。
type CouponUsage struct{ ent.Schema }

// Fields 定义 coupon_usages 表的券关联、订单号、减免金额与核销/退回状态字段。
func (CouponUsage) Fields() []ent.Field {
	return []ent.Field{
		field.Int("coupon_id").Positive(),
		field.Int("user_coupon_id").Positive(),
		field.Int("user_id").Positive(),
		field.String("order_no").NotEmpty().MaxLen(40).Unique(),
		field.Int64("discount_cents").Default(0),
		field.Int("status").Default(sharedmodel.CouponUsageStatusUsed).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Time("used_at").Default(time.Now).Immutable(),
		field.Time("refunded_at").Optional().Nillable(),
	}
}

// Indexes 定义按优惠券与用户分页查询使用记录的索引。
func (CouponUsage) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("coupon_id", "used_at"),
		index.Fields("user_id", "used_at"),
	}
}
