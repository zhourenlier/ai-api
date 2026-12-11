package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type ProcessedMessage struct{ ent.Schema }

func (ProcessedMessage) Fields() []ent.Field {
	return []ent.Field{
		field.String("consumer"),
		field.String("message_id"),
		field.Time("processed_at").Default(time.Now).Immutable(),
	}
}

func (ProcessedMessage) Indexes() []ent.Index {
	return []ent.Index{index.Fields("consumer", "message_id").Unique()}
}
