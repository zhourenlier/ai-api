package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AdminOperationLog is immutable evidence for a protected administration action.
type AdminOperationLog struct{ ent.Schema }

func (AdminOperationLog) Fields() []ent.Field {
	return []ent.Field{
		field.Int("admin_id").Optional().Nillable(),
		field.String("actor_username").Default(""),
		field.String("permission_code").Default(""),
		field.String("action").NotEmpty(),
		field.String("target_type").Default(""),
		field.String("target_id").Default(""),
		field.String("request_id").Default(""),
		field.String("ip").Default(""),
		field.String("user_agent").Default(""),
		field.String("result").NotEmpty(),
		field.String("error_code").Default(""),
		field.Int64("duration_ms").Default(0),
		field.String("change_summary").Default("{}"),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (AdminOperationLog) Indexes() []ent.Index {
	return []ent.Index{index.Fields("created_at"), index.Fields("admin_id"), index.Fields("action")}
}
