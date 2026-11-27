package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// FriendRequest holds the schema for friend requests between users.
type FriendRequest struct {
	ent.Schema
}

// Fields of the FriendRequest.
func (FriendRequest) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New).Immutable(),

		field.UUID("from_user_id", uuid.UUID{}),
		field.UUID("to_user_id", uuid.UUID{}),

		field.Enum("status").Values("pending", "accepted", "rejected").Default("pending"),

		// Where did this friend request originate?
		field.Enum("source").Values("direct", "random", "interest", "group").Default("direct"),

		// Reference to the conversation where they met (for random/interest)
		field.UUID("source_conversation_id", uuid.UUID{}).Optional().Nillable(),

		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("responded_at").Optional().Nillable(),
	}
}

// Edges of the FriendRequest.
func (FriendRequest) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("from_user", User.Type).
			Ref("sent_friend_requests").
			Field("from_user_id").
			Unique().
			Required(),
		edge.From("to_user", User.Type).
			Ref("received_friend_requests").
			Field("to_user_id").
			Unique().
			Required(),
	}
}

// Indexes of the FriendRequest.
func (FriendRequest) Indexes() []ent.Index {
	return []ent.Index{
		// One pending request per direction
		index.Fields("from_user_id", "to_user_id").Unique(),
		index.Fields("to_user_id", "status"),   // For listing incoming pending requests
		index.Fields("from_user_id", "status"), // For listing outgoing requests
	}
}
