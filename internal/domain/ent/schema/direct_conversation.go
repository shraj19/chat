package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// DirectConversation holds the schema for 1:1 chats (DM, random match, interest match).
type DirectConversation struct {
	ent.Schema
}

// Fields of the DirectConversation.
func (DirectConversation) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New).Immutable(),

		// Type of 1:1 conversation
		field.Enum("type").Values("dm", "random", "interest").Default("dm"),

		// The two participants
		field.UUID("user1_id", uuid.UUID{}),
		field.UUID("user2_id", uuid.UUID{}),

		// Temporary aliases for random/interest chats (hidden real identity)
		field.String("user1_alias").Optional().Nillable(),
		field.String("user2_alias").Optional().Nillable(),

		// When a random/interest chat becomes a real DM after friending
		field.Bool("converted_to_dm").Default(false),

		// For ephemeral chats that expire if no friend request
		field.Time("expires_at").Optional().Nillable(),

		// Denormalized for efficient list queries (updated on new message)
		field.String("last_message_content").Optional().Nillable(),
		field.Time("last_message_at").Optional().Nillable(),
		field.UUID("last_message_sender_id", uuid.UUID{}).Optional().Nillable(),

		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

// Edges of the DirectConversation.
func (DirectConversation) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("user1", User.Type).
			Ref("dm_as_user1").
			Field("user1_id").
			Unique().
			Required(),
		edge.From("user2", User.Type).
			Ref("dm_as_user2").
			Field("user2_id").
			Unique().
			Required(),
	}
}

// Indexes of the DirectConversation.
func (DirectConversation) Indexes() []ent.Index {
	return []ent.Index{
		// Ensure unique DM between two users (only for type='dm')
		// user1_id should always be < user2_id (enforced in app logic)
		index.Fields("user1_id", "user2_id").
			Unique().
			Annotations(entsql.IndexWhere("type = 'dm'")),

		// For listing user's conversations
		index.Fields("user1_id"),
		index.Fields("user2_id"),

		// For sorting by recent activity
		index.Fields("last_message_at"),
	}
}
