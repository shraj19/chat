package message

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/pkg/logger"
)

var (
	ErrNotParticipant   = errors.New("not a participant")
	ErrInvalidMessage   = errors.New("invalid message")
	ErrDuplicateMessage = errors.New("duplicate message")
)

type Service struct {
	msgCreator       MessageCreator
	participantCache ParticipantChecker
	publisher        EventPublisher
	dedup            DedupChecker
}

// MessageCreator creates messages.
type MessageCreator interface {
	Create(ctx context.Context, conversationID, senderID uuid.UUID, content string) (*ent.Message, error)
}

// DedupChecker handles message deduplication.
type DedupChecker interface {
	IsDuplicate(ctx context.Context, clientID string) (bool, error)
}

type EventPublisher interface {
	Publish(ctx context.Context, msg *OutMessage) error
}

type OutMessage struct {
	Type           string    `json:"type"`
	ID             uuid.UUID `json:"id"`
	SenderID       uuid.UUID `json:"sender_id"`
	SenderUsername string    `json:"sender_username"`
	ConversationID uuid.UUID `json:"conversation_id"`
	Content        string    `json:"content"`
	CreatedAt      time.Time `json:"created_at"`
}

func NewService(msgCreator MessageCreator, participantCache ParticipantChecker, publisher EventPublisher, dedup DedupChecker) *Service {
	return &Service{
		msgCreator:       msgCreator,
		participantCache: participantCache,
		publisher:        publisher,
		dedup:            dedup,
	}
}

func (s *Service) Create(ctx context.Context, userID, conversationID uuid.UUID, content, username, clientID string) (*OutMessage, error) {
	if userID == uuid.Nil || conversationID == uuid.Nil || strings.TrimSpace(content) == "" {
		return nil, ErrInvalidMessage
	}

	// Idempotency check
	if clientID != "" && s.dedup != nil {
		isDup, err := s.dedup.IsDuplicate(ctx, clientID)
		if err != nil {
			logger.Warn("Dedup check failed", "error", err)
		} else if isDup {
			return nil, ErrDuplicateMessage
		}
	}

	// Participant check
	isParticipant, err := s.participantCache.IsParticipant(ctx, conversationID, userID)
	if err != nil {
		return nil, err
	}
	if !isParticipant {
		return nil, ErrNotParticipant
	}

	msg, err := s.msgCreator.Create(ctx, conversationID, userID, content)
	if err != nil {
		return nil, err
	}

	outMsg := &OutMessage{
		Type:           "message",
		ID:             msg.ID,
		SenderID:       msg.SenderID,
		SenderUsername: username,
		ConversationID: msg.ConversationID,
		Content:        msg.Content,
		CreatedAt:      msg.CreatedAt,
	}

	if s.publisher != nil {
		if err := s.publisher.Publish(ctx, outMsg); err != nil {
			logger.Error("Failed to publish message", "error", err)
		}
	}

	return outMsg, nil
}
