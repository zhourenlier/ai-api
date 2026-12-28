package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// OrderRefund 定义单个产品子库中的订单退款单表模型（承载后台退款、优惠券原路退回与三方退款原始报文留档）。
type OrderRefund struct{ ent.Schema }

// Fields 定义 order_refunds 表的退款单号、原单关联、退款金额、退券 ID、状态与操作管理员字段。
func (OrderRefund) Fields() []ent.Field {
	return []ent.Field{
		field.String("refund_no").NotEmpty().MaxLen(40).Unique(),
		field.Int("order_id").Positive(),
		field.String("order_no").NotEmpty().MaxLen(40),
		field.Int("user_id").Positive(),
		field.Int("pay_channel").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("pay_account_id").Default(0),
		field.Int64("refund_cents").Default(0),
		field.Int("user_coupon_id").Default(0),
		field.Int("status").Default(sharedmodel.OrderRefundStatusProcessing).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("channel_refund_no").Default("").MaxLen(128),
		field.String("reason").Default("").MaxLen(255),
		field.Int("operator_admin_id").Default(0),
		field.JSON("refund_notify_raw", map[string]any{}).Optional().SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.Time("refunded_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按订单号与用户检索退款记录的索引（单笔订单防重退部分唯一索引由 Atlas SQL 精确维护）。
func (OrderRefund) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("order_no"),
		index.Fields("user_id", "created_at"),
	}
}
