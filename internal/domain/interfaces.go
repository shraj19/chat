// Package domain defines shared interfaces and types used across the application.
// Interfaces are defined here when multiple packages depend on the same abstraction.
// This follows the Dependency Inversion Principle — depend on abstractions, not concretions.
package domain

import (
	"context"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
)

// -----------------------------------------------------------------------------
// User
// -----------------------------------------------------------------------------

// UserReader provides read operations for users.
type UserReader interface {
	GetByID(ctx context.Context, id uuid.UUID) (*ent.User, error)
	GetByUsername(ctx context.Context, username string) (*ent.User, error)
	GetByEmail(ctx context.Context, email string) (*ent.User, error)
	Search(ctx context.Context, query string, limit int) ([]*ent.User, error)
}

// UserWriter provides write operations for users.
type UserWriter interface {
	Create(ctx context.Context, username, passwordHash, email string) (*ent.User, error)
}

// UserStore combines read and write operations for users.
// Use the smaller interfaces (UserReader, UserWriter) when possible.
type UserStore interface {
	UserReader
	UserWriter
}

// -----------------------------------------------------------------------------
// Conversation
// -----------------------------------------------------------------------------

// ConversationReader provides read operations for conversations.
type ConversationReader interface {
	GetByID(ctx context.Context, id uuid.UUID) (*ent.Conversation, error)
	GetByCanonicalName(ctx context.Context, canonicalName string) (*ent.Conversation, error)
	GetByUserID(ctx context.Context, userID uuid.UUID) ([]*ent.Conversation, error)
}

// ConversationWriter provides write operations for conversations.
type ConversationWriter interface {
	Create(ctx context.Context, convType, title, displayName, canonicalName string) (*ent.Conversation, error)
	CreateWithParticipants(ctx context.Context, convType, title, displayName, canonicalName string, usernames []string) (*ent.Conversation, error)
}

// ConversationStore combines read and write operations for conversations.
type ConversationStore interface {
	ConversationReader
	ConversationWriter
}

// -----------------------------------------------------------------------------
// Participants
// -----------------------------------------------------------------------------

// ParticipantReader provides read operations for conversation participants.
type ParticipantReader interface {
	IsParticipant(ctx context.Context, conversationID, userID uuid.UUID) (bool, error)
	GetParticipants(ctx context.Context, conversationID uuid.UUID) ([]uuid.UUID, error)
	GetFriends(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
}

// ParticipantWriter provides write operations for conversation participants.
type ParticipantWriter interface {
	AddParticipant(ctx context.Context, conversationID, userID uuid.UUID) error
	RemoveParticipant(ctx context.Context, conversationID, userID uuid.UUID) error
}

// ParticipantStore combines read and write operations for participants.
type ParticipantStore interface {
	ParticipantReader
	ParticipantWriter
}

// ParticipantChecker is a minimal interface for checking participation.
// Use this when you only need to verify membership (e.g., in caches, middleware).
type ParticipantChecker interface {
	IsParticipant(ctx context.Context, conversationID, userID uuid.UUID) (bool, error)
}

// -----------------------------------------------------------------------------
// Messages
// -----------------------------------------------------------------------------

// MessageReader provides read operations for messages.
type MessageReader interface {
	GetByID(ctx context.Context, id uuid.UUID) (*ent.Message, error)
}

// MessageWriter provides write operations for messages.
type MessageWriter interface {
	Create(ctx context.Context, conversationID, senderID uuid.UUID, content string) (*ent.Message, error)
}

// MessageStore combines read and write operations for messages.
type MessageStore interface {
	MessageReader
	MessageWriter
}

// -----------------------------------------------------------------------------
// Presence
// -----------------------------------------------------------------------------

// PresenceTracker tracks user online/offline status.
type PresenceTracker interface {
	Update(ctx context.Context, userID uuid.UUID) error
	GetBulk(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]bool, error)
}

// -----------------------------------------------------------------------------
// Events
// -----------------------------------------------------------------------------

// MessageEvent represents an outbound message for real-time delivery.
type MessageEvent struct {
	Type           string    `json:"type"`
	ID             uuid.UUID `json:"id"`
	SenderID       uuid.UUID `json:"sender_id"`
	SenderUsername string    `json:"sender_username"`
	ConversationID uuid.UUID `json:"conversation_id"`
	Content        string    `json:"content"`
	CreatedAt      time.Time `json:"created_at"`
}

// EventPublisher publishes events for real-time delivery.
type EventPublisher interface {
	Publish(ctx context.Context, msg *MessageEvent) error
}
