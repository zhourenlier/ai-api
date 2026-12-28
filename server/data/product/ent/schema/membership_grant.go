package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// MembershipGrant 定义单个产品子库中的会员套餐版本授权记录账本（来源：订单/管理员，支撑退款精准回收）。
type MembershipGrant struct{ ent.Schema }

// Fields 定义 membership_grants 表的授权来源、关联订单/套餐/管理员、版本（1~4）、折算秒数与回收状态字段。
func (MembershipGrant) Fields() []ent.Field {
	return []ent.Field{
		field.Int("user_id").Positive(),
		field.Int("source_type").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("order_no").Default("").MaxLen(40),
		field.Int("plan_id").Default(0),
		field.Int("operator_admin_id").Default(0),
		field.Int("version").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Bool("is_lifetime").Default(false),
		field.String("duration_unit").NotEmpty().MaxLen(16),
		field.Int("duration_value").Default(0),
		field.Int64("granted_seconds").Default(0),
		field.Time("start_at"),
		field.Time("end_at").Optional().Nillable(),
		field.Int("status").Default(sharedmodel.MembershipGrantStatusActive).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Time("revoked_at").Optional().Nillable(),
		field.String("remark").Default("").MaxLen(255),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按用户有效账本与关联订单号查询授权记录的索引。
func (MembershipGrant) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "status", "created_at"),
		index.Fields("order_no"),
	}
}
