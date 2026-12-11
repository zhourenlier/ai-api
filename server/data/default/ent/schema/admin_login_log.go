package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AdminLoginLog records successful and failed authentication events.
type AdminLoginLog struct{ ent.Schema }

func (AdminLoginLog) Fields() []ent.Field {
	return []ent.Field{
		field.Int("admin_id").Optional().Nillable(),
		field.String("username").NotEmpty(),
		field.String("event").NotEmpty(),
		field.String("result").NotEmpty(),
		field.String("reason").Default(""),
		field.String("request_id").Default(""),
		field.String("ip").Default(""),
		field.String("user_agent").Default(""),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (AdminLoginLog) Indexes() []ent.Index {
	return []ent.Index{index.Fields("created_at"), index.Fields("admin_id"), index.Fields("username")}
}
