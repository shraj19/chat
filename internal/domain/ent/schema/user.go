package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// User holds the schema definition for the User entity.
type User struct {
	ent.Schema
}

// Fields of the User.
func (User) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New).Immutable(),
		field.String("username").Unique().NotEmpty().MaxLen(20),
		field.String("password_hash").NotEmpty().Sensitive(),
		field.String("email").Unique().NotEmpty(),

		// Profile fields (new)
		field.String("bio").Optional().Nillable().MaxLen(200),
		field.String("avatar_url").Optional().Nillable(),

		// Interests as JSON array (e.g., ["music", "coding", "gaming"])
		field.JSON("interests", []string{}).Optional(),

		// Visibility settings as JSON
		// {"avatar": "everyone", "bio": "friends", "interests": "everyone", "online": "friends"}
		// Values: "everyone" | "friends" | "none"
		field.JSON("visibility", map[string]string{}).Optional(),

		field.Time("created_at").Default(time.Now).Immutable(),
	}
}

// Edges of the User.
func (User) Edges() []ent.Edge {
	return []ent.Edge{
		// Legacy edges (keep for now, will remove later)
		edge.To("messages", Message.Type),
		edge.To("participations", ConversationParticipant.Type),

		// Direct conversations (1:1 chats)
		edge.To("dm_as_user1", DirectConversation.Type),
		edge.To("dm_as_user2", DirectConversation.Type),

		// Groups
		edge.To("owned_groups", Group.Type),
		edge.To("group_memberships", GroupMember.Type),
		edge.To("group_join_requests", GroupJoinRequest.Type),

		// Friend requests
		edge.To("sent_friend_requests", FriendRequest.Type),
		edge.To("received_friend_requests", FriendRequest.Type),
	}
}

// Indexes of the User.
func (User) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("username").Unique(),
		index.Fields("email").Unique(),
	}
}
