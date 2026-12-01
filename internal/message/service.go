package message

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain"
	"chat-v2/internal/pkg/logger"
)

var (
	ErrNotParticipant   = errors.New("not a participant")
	ErrInvalidMessage   = errors.New("invalid message")
	ErrDuplicateMessage = errors.New("duplicate message")
	ErrInvalidTarget    = errors.New("invalid conversation target")
)

// DMTargetRepo provides membership checks and metadata updates for direct conversations.
type DMTargetRepo interface {
	IsParticipant(ctx context.Context, dmID, userID uuid.UUID) (bool, error)
	UpdateLastMessage(ctx context.Context, dmID, senderID uuid.UUID, content string, at time.Time) error
}

// GroupTargetRepo provides membership checks and metadata updates for group conversations.
type GroupTargetRepo interface {
	IsMember(ctx context.Context, groupID, userID uuid.UUID) (bool, error)
	UpdateLastMessage(ctx context.Context, groupID, senderID uuid.UUID, content string, at time.Time) error
}

// DedupChecker handles message deduplication via client-provided IDs, scoped to the user.
type DedupChecker interface {
	IsDuplicate(ctx context.Context, userID, clientMsgID string) (bool, error)
}

// Service handles sending messages to both DM and group conversations,
// persisting them in MongoDB, updating Postgres metadata, and publishing events.
type Service struct {
	msgRepo   domain.MessageRepository
	dmRepo    DMTargetRepo
	groupRepo GroupTargetRepo
	publisher domain.EventPublisher
	dedup     DedupChecker
}

// NewService creates a unified message Service for DM and group targets.
func NewService(
	msgRepo domain.MessageRepository,
	dmRepo DMTargetRepo,
	groupRepo GroupTargetRepo,
	publisher domain.EventPublisher,
	dedup DedupChecker,
) *Service {
	return &Service{
		msgRepo:   msgRepo,
		dmRepo:    dmRepo,
		groupRepo: groupRepo,
		publisher: publisher,
		dedup:     dedup,
	}
}

// Send validates, authorizes, persists, and publishes a message for a DM or group target.
func (s *Service) Send(
	ctx context.Context,
	userID, targetID uuid.UUID,
	targetType domain.ConversationType,
	content, username, clientMsgID string,
) (*domain.MessageEvent, error) {
	if userID == uuid.Nil || targetID == uuid.Nil || strings.TrimSpace(content) == "" {
		return nil, ErrInvalidMessage
	}
	if !targetType.IsValid() {
		return nil, ErrInvalidTarget
	}

	// Idempotency check
	if clientMsgID != "" && s.dedup != nil {
		isDup, err := s.dedup.IsDuplicate(ctx, userID.String(), clientMsgID)
		if err != nil {
			logger.Warn("Dedup check failed", "error", err)
		} else if isDup {
			return nil, ErrDuplicateMessage
		}
	}

	// Authorize sender against the target conversation
	var (
		authorized bool
		err        error
	)
	switch targetType {
	case domain.ConversationTypeDM:
		if s.dmRepo == nil {
			return nil, ErrInvalidTarget
		}
		authorized, err = s.dmRepo.IsParticipant(ctx, targetID, userID)
	case domain.ConversationTypeGroup:
		if s.groupRepo == nil {
			return nil, ErrInvalidTarget
		}
		authorized, err = s.groupRepo.IsMember(ctx, targetID, userID)
	}
	if err != nil {
		return nil, err
	}
	if !authorized {
		return nil, ErrNotParticipant
	}

	// Persist in MongoDB
	msg := &domain.Message{
		SenderID: userID,
		Content:  content,
	}
	if targetType == domain.ConversationTypeDM {
		msg.DMID = &targetID
	} else {
		msg.GroupID = &targetID
	}

	if err := s.msgRepo.Create(ctx, msg); err != nil {
		return nil, err
	}

	// Best-effort update of last_message_* metadata in Postgres
	switch targetType {
	case domain.ConversationTypeDM:
		if err := s.dmRepo.UpdateLastMessage(ctx, targetID, userID, content, msg.CreatedAt); err != nil {
			logger.Warn("Failed to update DM last_message_at", "error", err, "dm_id", targetID)
		}
	case domain.ConversationTypeGroup:
		if err := s.groupRepo.UpdateLastMessage(ctx, targetID, userID, content, msg.CreatedAt); err != nil {
			logger.Warn("Failed to update group last_message_at", "error", err, "group_id", targetID)
		}
	}

	event := &domain.MessageEvent{
		Type:             "message",
		ID:               msg.ID,
		SenderID:         msg.SenderID,
		SenderUsername:   username,
		ConversationID:   targetID,
		ConversationType: targetType,
		Content:          msg.Content,
		CreatedAt:        msg.CreatedAt,
		ClientMsgID:      clientMsgID,
	}

	if s.publisher != nil {
		if err := s.publisher.Publish(ctx, event); err != nil {
			logger.Error("Failed to publish message", "error", err)
		}
	}

	return event, nil
}
