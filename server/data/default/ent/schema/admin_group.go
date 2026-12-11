package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// AdminGroup collects the permission grants assigned to administrators.
type AdminGroup struct{ ent.Schema }

func (AdminGroup) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "admin_roles"}}
}

func (AdminGroup) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").NotEmpty().Unique(),
		field.String("description").Default(""),
		field.Bool("is_root").Default(false),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (AdminGroup) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("admins", Admin.Type).Ref("groups"),
		edge.To("permissions", Permission.Type),
	}
}
