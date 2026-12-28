package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// PaymentAccount 定义主库中的全局支付收单账号池模型（兼容支付宝双签名模式与微信一商户多 AppID）。
type PaymentAccount struct{ ent.Schema }

// Fields 定义 payment_accounts 表的渠道、唯一编码、商户号、AppID、签名模式、沙箱标记与加密凭证 JSONB。
func (PaymentAccount) Fields() []ent.Field {
	return []ent.Field{
		field.Int("provider").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("code").NotEmpty().MaxLen(64).Unique(),
		field.String("name").NotEmpty().MaxLen(100),
		field.String("mch_id").Default("").MaxLen(64),
		field.String("app_id").Default("").MaxLen(64),
		field.Int("sign_mode").Default(sharedmodel.PaymentSignModePublicKey).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Bool("is_sandbox").Default(false),
		field.JSON("config", sharedmodel.PaymentAccountConfig{}).SchemaType(map[string]string{
			dialect.Postgres: "jsonb",
		}),
		field.Int("status").Default(sharedmodel.PaymentAccountStatusEnabled).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("remark").Default("").MaxLen(255),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按渠道+状态、渠道+AppID、渠道+商户号快速检索支付账号的索引。
func (PaymentAccount) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("provider", "status"),
		index.Fields("provider", "app_id"),
		index.Fields("provider", "mch_id"),
	}
}
