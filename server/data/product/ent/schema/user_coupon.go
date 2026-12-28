package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// UserCoupon 定义单个产品子库中的用户持券实例表（我的优惠券）。
type UserCoupon struct{ ent.Schema }

// Fields 定义 user_coupons 表的归属用户、模板关联、状态、订单绑定与到期时间字段。
func (UserCoupon) Fields() []ent.Field {
	return []ent.Field{
		field.Int("coupon_id").Positive(),
		field.Int("user_id").Positive(),
		field.Int("status").Default(sharedmodel.UserCouponStatusUnused).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("order_no").Default("").MaxLen(40),
		field.Time("expire_at"),
		field.Time("claimed_at").Default(time.Now).Immutable(),
		field.Time("used_at").Optional().Nillable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按用户状态、模板与订单号反查持券记录的索引。
func (UserCoupon) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "status", "expire_at"),
		index.Fields("coupon_id", "user_id"),
		index.Fields("order_no"),
	}
}
