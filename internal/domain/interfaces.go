// Package domain defines shared interfaces and types used across the application.
// Interfaces are defined here when multiple packages depend on the same abstraction.
// This follows the Dependency Inversion Principle — depend on abstractions, not concretions.
package domain

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
)

// ConversationType identifies the backing conversation model.
type ConversationType string

const (
	ConversationTypeDM    ConversationType = "dm"
	ConversationTypeGroup ConversationType = "group"
)

// IsValid reports whether t is a supported conversation type.
func (t ConversationType) IsValid() bool {
	return t == ConversationTypeDM || t == ConversationTypeGroup
}

var ErrInvalidCursor = errors.New("invalid cursor")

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

// Message is a domain type for messages (decoupled from storage).
// Only SenderID is persisted in MongoDB; SenderUsername is hydrated at read/delivery time.
type Message struct {
	ID             string     `json:"id"`
	DMID           *uuid.UUID `json:"dm_id,omitempty"`
	GroupID        *uuid.UUID `json:"group_id,omitempty"`
	SenderID       uuid.UUID  `json:"sender_id"`
	SenderUsername string     `json:"sender_username,omitempty"`
	Content        string     `json:"content"`
	RequestHash    string     `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
}

// MessageCursor identifies a position in a conversation's message history for keyset pagination.
type MessageCursor struct {
	CreatedAt time.Time `json:"created_at"`
	ID        string    `json:"id"`
}

// EncodeMessageCursor encodes a cursor into an opaque base64 token.
func EncodeMessageCursor(c MessageCursor) string {
	b, _ := json.Marshal(c)
	return base64.URLEncoding.EncodeToString(b)
}

// DecodeMessageCursor decodes an opaque cursor token produced by EncodeMessageCursor.
func DecodeMessageCursor(s string) (*MessageCursor, error) {
	if s == "" {
		return nil, ErrInvalidCursor
	}
	b, err := base64.URLEncoding.DecodeString(s)
	if err != nil {
		// Fall back to StdEncoding for backward compatibility with standard base64 cursors.
		b, err = base64.StdEncoding.DecodeString(s)
		if err != nil {
			return nil, ErrInvalidCursor
		}
	}
	var c MessageCursor
	if err := json.Unmarshal(b, &c); err != nil || c.ID == "" || c.CreatedAt.IsZero() {
		return nil, ErrInvalidCursor
	}
	return &c, nil
}

// MessagePage holds a page of messages ordered oldest-first along with pagination metadata.
type MessagePage struct {
	Messages   []*Message `json:"messages"`
	NextCursor string     `json:"next_cursor,omitempty"`
	HasMore    bool       `json:"has_more"`
}

// MessageRepository defines message storage operations.
// Implemented by MongoDB (primary) or any other store.
type MessageRepository interface {
	// Create inserts a new message. Exactly one of DMID or GroupID must be set.
	Create(ctx context.Context, msg *Message) error

	// FindByDMID returns paginated messages (oldest-first) for a direct conversation.
	FindByDMID(ctx context.Context, dmID uuid.UUID, before *MessageCursor, limit int) (*MessagePage, error)

	// FindByGroupID returns paginated messages (oldest-first) for a group conversation.
	FindByGroupID(ctx context.Context, groupID uuid.UUID, before *MessageCursor, limit int) (*MessagePage, error)

	// GetLatestByDMID returns the most recent message for a DM, or (nil, nil) if empty.
	GetLatestByDMID(ctx context.Context, dmID uuid.UUID) (*Message, error)

	// GetLatestByGroupID returns the most recent message for a group, or (nil, nil) if empty.
	GetLatestByGroupID(ctx context.Context, groupID uuid.UUID) (*Message, error)
}

// Legacy interfaces for old Ent-based message store (to be removed)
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
	Type             string           `json:"type"`
	ID               string           `json:"id"`
	SenderID         uuid.UUID        `json:"sender_id"`
	SenderUsername   string           `json:"sender_username"`
	ConversationID   uuid.UUID        `json:"conversation_id"`
	ConversationType ConversationType `json:"conversation_type"`
	Content          string           `json:"content"`
	CreatedAt        time.Time        `json:"created_at"`
	ClientMsgID 	 string           `json:"client_id,omitempty"` // Optional client-provided ID for deduplication
}

// EventPublisher publishes events for real-time delivery.
type EventPublisher interface {
	Publish(ctx context.Context, msg *MessageEvent) (deliveredLocally bool, err error)
}
