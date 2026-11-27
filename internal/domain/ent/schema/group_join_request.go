package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// GroupJoinRequest holds the schema for requests to join private groups.
type GroupJoinRequest struct {
	ent.Schema
}

// Fields of the GroupJoinRequest.
func (GroupJoinRequest) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New).Immutable(),

		field.UUID("group_id", uuid.UUID{}),
		field.UUID("user_id", uuid.UUID{}),

		field.Enum("status").Values("pending", "accepted", "rejected").Default("pending"),

		// Optional message with the request
		field.String("message").Optional().Nillable().MaxLen(200),

		// Who handled the request (admin/owner)
		field.UUID("handled_by", uuid.UUID{}).Optional().Nillable(),
		field.Time("handled_at").Optional().Nillable(),

		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

// Edges of the GroupJoinRequest.
func (GroupJoinRequest) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("group", Group.Type).
			Ref("join_requests").
			Field("group_id").
			Unique().
			Required(),
		edge.From("user", User.Type).
			Ref("group_join_requests").
			Field("user_id").
			Unique().
			Required(),
	}
}

// Indexes of the GroupJoinRequest.
func (GroupJoinRequest) Indexes() []ent.Index {
	return []ent.Index{
		// One pending request per user per group
		index.Fields("group_id", "user_id", "status"),
		index.Fields("group_id", "status"), // For listing pending requests
		index.Fields("user_id"),            // For user's request history
	}
}
