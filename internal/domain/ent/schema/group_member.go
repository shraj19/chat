package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// GroupMember holds the schema for group membership.
type GroupMember struct {
	ent.Schema
}

// Fields of the GroupMember.
func (GroupMember) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("id", uuid.UUID{}).Default(uuid.New).Immutable(),

		field.UUID("group_id", uuid.UUID{}),
		field.UUID("user_id", uuid.UUID{}),

		// Role within the group ("owner", "admin", "member")
		field.Enum("role").Values("owner", "admin", "member").Default("member"),

		field.Time("joined_at").Default(time.Now).Immutable(),
	}
}

// Edges of the GroupMember.
func (GroupMember) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("group", Group.Type).
			Ref("members").
			Field("group_id").
			Unique().
			Required(),
		edge.From("user", User.Type).
			Ref("group_memberships").
			Field("user_id").
			Unique().
			Required(),
	}
}

// Indexes of the GroupMember.
func (GroupMember) Indexes() []ent.Index {
	return []ent.Index{
		// One membership per user per group
		index.Fields("group_id", "user_id").Unique(),
		index.Fields("user_id"), // For listing user's groups
	}
}
