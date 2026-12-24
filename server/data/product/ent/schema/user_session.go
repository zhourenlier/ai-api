package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// UserSession 定义单个产品子库中的用户登录会话表，同时承担在线设备上限控制、双 Token 刷新与登录记录职责。
type UserSession struct{ ent.Schema }

// Fields 定义 user_sessions 表字段，记录设备信息、Token 代号、刷新凭证哈希及吊销状态。
func (UserSession) Fields() []ent.Field {
	return []ent.Field{
		field.String("id").MaxLen(64).NotEmpty().Immutable(),
		field.Int("user_id").Positive(),
		field.String("device_code").NotEmpty().MaxLen(128),
		field.Int("os").Default(0).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("ip").Optional().Nillable().MaxLen(64),
		field.String("user_agent").Default("").MaxLen(512),
		field.Int("login_way").Default(sharedmodel.UserRegisterWayPassword).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Int("token_gen").Default(1),
		field.String("refresh_hash").NotEmpty().MaxLen(64).Sensitive(),
		field.String("prev_refresh_hash").Optional().Nillable().MaxLen(64).Sensitive(),
		field.Time("prev_valid_until").Optional().Nillable(),
		field.Time("refresh_expires_at"),
		field.Time("last_refreshed_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("revoked_at").Optional().Nillable(),
		field.Int("revoke_reason").Optional().Nillable().SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
	}
}

// Indexes 定义在线会话局部索引、登录历史倒序查询索引及定时清理 BRIN 索引。
func (UserSession) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "created_at").
			StorageKey("idx_user_sessions_active_user_created").
			Annotations(entsql.IndexWhere("revoked_at IS NULL")),
		index.Fields("user_id", "created_at").
			StorageKey("idx_user_sessions_user_created"),
		index.Fields("created_at").Annotations(entsql.IndexType("BRIN")),
	}
}
