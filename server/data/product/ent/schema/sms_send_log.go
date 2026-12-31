package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// SmsSendLog 定义单个产品子库中的短信发送流水按月分区表模型（严禁包含明文验证码或模板参数列）。
type SmsSendLog struct{ ent.Schema }

// Annotations 显式绑定 PostgreSQL 物理分区父表名称 sms_send_logs。
func (SmsSendLog) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Annotation{Table: "sms_send_logs"},
	}
}

// Fields 定义 sms_send_logs 表的投递追踪、状态、耗时、网关流水与脱敏错误字段。
func (SmsSendLog) Fields() []ent.Field {
	return []ent.Field{
		field.String("message_id").NotEmpty().MaxLen(64),
		field.String("correlation_id").Default("").MaxLen(64),
		field.String("phone").NotEmpty().MaxLen(32),
		field.String("scene").NotEmpty().MaxLen(32),
		field.String("provider").NotEmpty().MaxLen(32),
		field.String("sign_name").Default("").MaxLen(64),
		field.String("template_id").Default("").MaxLen(64),
		field.Int("status").SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("retry_count").Default(0).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int64("duration_ms").Default(0),
		field.String("provider_request_id").Default("").MaxLen(128),
		field.String("provider_serial_no").Default("").MaxLen(128),
		field.String("error_code").Default("").MaxLen(64),
		field.String("error_message").Default("").MaxLen(512),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

// Indexes 定义按时间倒序分页、手机号、状态、消息 ID 排障及 90 天清理 BRIN 索引。
func (SmsSendLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("created_at", "id"),
		index.Fields("phone", "created_at"),
		index.Fields("status", "created_at"),
		index.Fields("message_id", "created_at"),
		index.Fields("created_at").Annotations(entsql.IndexType("BRIN")),
	}
}
