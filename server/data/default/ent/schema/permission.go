package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// Permission is a versioned, code-owned API permission catalogue entry.
type Permission struct{ ent.Schema }

func (Permission) Fields() []ent.Field {
	return []ent.Field{
		field.String("code").NotEmpty().Unique().Immutable(),
		field.String("name").NotEmpty(),
		field.String("module").NotEmpty(),
	}
}

func (Permission) Edges() []ent.Edge {
	return []ent.Edge{edge.From("groups", AdminGroup.Type).Ref("permissions")}
}
