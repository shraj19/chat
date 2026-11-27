package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// Group holds the schema for group conversations.
type Group struct {
	ent.Schema
}

// Fields of the Group.
func (Group) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New).Immutable(),

		field.String("name").NotEmpty().MaxLen(100),
		field.String("description").Optional().Nillable().MaxLen(500),

		// Public = anyone can join, Private = request/invite only
		field.Enum("type").Values("public", "private").Default("public"),

		field.UUID("owner_id", uuid.UUID{}),

		field.String("avatar_url").Optional().Nillable(),

		// Denormalized for efficient list queries
		field.String("last_message_content").Optional().Nillable(),
		field.Time("last_message_at").Optional().Nillable(),
		field.UUID("last_message_sender_id", uuid.UUID{}).Optional().Nillable(),

		field.Int("member_count").Default(0),

		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

// Edges of the Group.
func (Group) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("owner", User.Type).
			Ref("owned_groups").
			Field("owner_id").
			Unique().
			Required(),
		edge.To("members", GroupMember.Type),
		edge.To("join_requests", GroupJoinRequest.Type),
	}
}

// Indexes of the Group.
func (Group) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("owner_id"),
		index.Fields("type"),
		index.Fields("last_message_at"),
		index.Fields("name"), // For search
	}
}
