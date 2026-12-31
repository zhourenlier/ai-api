package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// Admin is an operator account for the administration service.
type Admin struct{ ent.Schema }

func (Admin) Fields() []ent.Field {
	return []ent.Field{
		field.String("username").NotEmpty().Unique().Immutable(),
		field.String("display_name").NotEmpty(),
		field.String("password_hash").NotEmpty().Sensitive(),
		field.Int("status").Default(sharedmodel.AdminStatusEnabled).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Bool("is_root").Default(false),
		field.Int("token_version").Default(1),
		field.String("totp_secret_enc").Default("").Sensitive(),
		field.Bool("totp_enabled").Default(false),
		field.Time("password_changed_at").Optional().Nillable(),
		field.Time("deleted_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

func (Admin) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("groups", AdminGroup.Type),
		edge.To("sessions", AdminSession.Type),
	}
}

func (Admin) Indexes() []ent.Index {
	return []ent.Index{index.Fields("status"), index.Fields("deleted_at")}
}
