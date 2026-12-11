package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// AdminSession permits JWT logout and immediate invalidation of an operator session.
type AdminSession struct{ ent.Schema }

func (AdminSession) Fields() []ent.Field {
	return []ent.Field{
		field.String("jti").NotEmpty().Unique().Immutable(),
		field.Time("expires_at"),
		field.Time("revoked_at").Optional().Nillable(),
		field.String("ip").Default(""),
		field.String("user_agent").Default(""),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

func (AdminSession) Edges() []ent.Edge {
	return []ent.Edge{edge.From("admin", Admin.Type).Ref("sessions").Unique().Required()}
}

func (AdminSession) Indexes() []ent.Index { return []ent.Index{index.Fields("expires_at")} }
