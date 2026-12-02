package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// Message holds the schema definition for the Message entity.
type Message struct {
	ent.Schema
}

// Fields of the Message.
func (Message) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New).Immutable(),
		field.UUID("dm_id", uuid.UUID{}).Optional().Nillable(),
		field.UUID("group_id", uuid.UUID{}).Optional().Nillable(),
		field.UUID("sender_id", uuid.UUID{}),
		// client_msg_id is the client-provided idempotency key. Optional at the
		// schema level so requests without an idempotency key are supported.
		field.String("client_msg_id").Optional().Nillable(),
		// request_hash is a hash of the semantically relevant request fields
		// (target identity + content) used to detect idempotency-key reuse with
		// a different payload.
		field.String("request_hash").Optional().Nillable(),
		field.String("content").NotEmpty(),
		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

// Annotations of the Message.
func (Message) Annotations() []schema.Annotation {
	return []schema.Annotation{
		entsql.Checks(map[string]string{
			"chk_message_target": "(dm_id IS NOT NULL AND group_id IS NULL) OR (dm_id IS NULL AND group_id IS NOT NULL)",
		}),
	}
}

// Edges of the Message.
func (Message) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("sender", User.Type).
			Ref("messages").
			Field("sender_id").
			Unique().
			Required(),
	}
}

// Indexes of the Message.
func (Message) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("dm_id", "created_at", "id").
			Annotations(
				entsql.DescColumns("created_at", "id"),
				entsql.IndexWhere("dm_id IS NOT NULL"),
			),
		index.Fields("group_id", "created_at", "id").
			Annotations(
				entsql.DescColumns("created_at", "id"),
				entsql.IndexWhere("group_id IS NOT NULL"),
			),
		// Unique idempotency constraint: at most one message per
		// (sender_id, client_msg_id). Partial index so NULL client_msg_id
		// values don't collide.
		index.Fields("sender_id", "client_msg_id").
			Unique().
			Annotations(entsql.IndexWhere("client_msg_id IS NOT NULL")),
	}
}
