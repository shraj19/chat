package message

import (
	"github.com/google/uuid"
	"github.com/kamva/mgm/v3"
)

// MongoMessage is the MongoDB document model for messages.
// Separate from the legacy Message struct used by Ent repository.
type MongoMessage struct {
	mgm.DefaultModel `bson:",inline"`

	// One of DMID or GroupID should be set, depending on the type of message.
	DMID    *uuid.UUID `bson:"dm_id,omitempty" json:"dm_id,omitempty"`
	GroupID *uuid.UUID `bson:"group_id,omitempty" json:"group_id,omitempty"`

	SenderID uuid.UUID `bson:"sender_id" json:"sender_id"`
	Content  string    `bson:"content" json:"content"`
}

// CollectionName returns the MongoDB collection name.
func (m *MongoMessage) CollectionName() string {
	return "messages"
}
