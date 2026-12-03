package message

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/google/uuid"

	"chat-v2/internal/constants"
	"chat-v2/internal/domain"
	"chat-v2/internal/pkg/logger"
)

var (
	ErrNotParticipant   = errors.New("not a participant")
	ErrInvalidMessage   = errors.New("invalid message")
	ErrDuplicateMessage = errors.New("duplicate message")
	ErrInvalidTarget    = errors.New("invalid conversation target")
	ErrHashMismatch     = errors.New("client_msg_id reused with different payload")
)

// DMTargetRepo provides membership checks for direct conversations.
type DMTargetRepo interface {
	IsParticipant(ctx context.Context, dmID, userID uuid.UUID) (bool, error)
}

// GroupTargetRepo provides membership checks for group conversations.
type GroupTargetRepo interface {
	IsMember(ctx context.Context, groupID, userID uuid.UUID) (bool, error)
}

// MessageStoreRepo combines domain.MessageRepository with transactional
// idempotent message creation and parent metadata updates in PostgreSQL.
type MessageStoreRepo interface {
	domain.MessageRepository
	CreateIdempotentWithMetadata(
		ctx context.Context,
		senderID, targetID uuid.UUID,
		targetType domain.ConversationType,
		content, clientMsgID, requestHash string,
	) (*domain.Message, bool, error)
}

// Service handles sending messages to both DM and group conversations,
// persisting them transactionally in PostgreSQL and publishing events.
type Service struct {
	msgRepo   MessageStoreRepo
	dmRepo    DMTargetRepo
	groupRepo GroupTargetRepo
	publisher domain.EventPublisher
}

// NewService creates a unified message Service for DM and group targets.
func NewService(
	msgRepo MessageStoreRepo,
	dmRepo DMTargetRepo,
	groupRepo GroupTargetRepo,
	publisher domain.EventPublisher,
) *Service {
	return &Service{
		msgRepo:   msgRepo,
		dmRepo:    dmRepo,
		groupRepo: groupRepo,
		publisher: publisher,
	}
}

// requestHash computes a SHA-256 hash of the semantically relevant request
// fields: conversation identity and message content. The hash is hex-encoded
// so it is safe to persist in a UTF-8 text column.
func requestHash(conversationID uuid.UUID, content string) string {
	h := sha256.New()
	h.Write([]byte(conversationID.String()))
	h.Write([]byte(":"))
	h.Write([]byte(content))
	return hex.EncodeToString(h.Sum(nil))
}

// Send validates, authorizes, persists transactionally in PostgreSQL, and publishes a message.
func (s *Service) Send(
	ctx context.Context,
	userID, targetID uuid.UUID,
	targetType domain.ConversationType,
	content, username, clientMsgID string,
) (*domain.MessageEvent, error) {
	if userID == uuid.Nil || targetID == uuid.Nil || strings.TrimSpace(content) == "" ||
		len(content) > constants.MaxMessageLength {
		return nil, ErrInvalidMessage
	}
	if !targetType.IsValid() {
		return nil, ErrInvalidTarget
	}

	// Authorize sender against the target conversation BEFORE idempotency.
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

	// Persist message + update parent last_message_* metadata atomically in PostgreSQL.
	hash := requestHash(targetID, content)
	msg, isNew, err := s.msgRepo.CreateIdempotentWithMetadata(
		ctx, userID, targetID, targetType, content, clientMsgID, hash,
	)
	if err != nil {
		return nil, err
	}

	if !isNew {
		if msg.RequestHash != hash {
			return nil, ErrHashMismatch
		}
		return &domain.MessageEvent{
			Type:             "message",
			ID:               msg.ID,
			SenderID:         msg.SenderID,
			SenderUsername:   username,
			ConversationID:   targetID,
			ConversationType: targetType,
			Content:          msg.Content,
			CreatedAt:        msg.CreatedAt,
			ClientMsgID:      clientMsgID,
		}, nil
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

	// Publish only AFTER the PostgreSQL transaction has committed.
	if s.publisher != nil {
		if _, err := s.publisher.Publish(ctx, event); err != nil {
			logger.Error("Failed to publish message", "error", err)
		}
	}

	return event, nil
}
