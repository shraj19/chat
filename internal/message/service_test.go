package message_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain"
	"chat-v2/internal/message"
)

type mockMsgStoreRepo struct {
	created   []*domain.Message
	byKey     map[string]*domain.Message
	createErr error
}

func newMockMsgStoreRepo() *mockMsgStoreRepo {
	return &mockMsgStoreRepo{
		byKey: make(map[string]*domain.Message),
	}
}

func (m *mockMsgStoreRepo) Create(ctx context.Context, msg *domain.Message) error {
	if m.createErr != nil {
		return m.createErr
	}
	msg.ID = uuid.New().String()
	msg.CreatedAt = time.Now().UTC()
	m.created = append(m.created, msg)
	return nil
}

func (m *mockMsgStoreRepo) CreateIdempotentWithMetadata(
	ctx context.Context,
	senderID, targetID uuid.UUID,
	targetType domain.ConversationType,
	content, clientMsgID, requestHash string,
) (*domain.Message, bool, error) {
	if m.createErr != nil {
		return nil, false, m.createErr
	}
	if clientMsgID != "" {
		key := senderID.String() + ":" + clientMsgID
		if existing, ok := m.byKey[key]; ok {
			return existing, false, nil
		}
		msg := &domain.Message{
			ID:          uuid.New().String(),
			SenderID:    senderID,
			Content:     content,
			RequestHash: requestHash,
			CreatedAt:   time.Now().UTC(),
		}
		if targetType == domain.ConversationTypeDM {
			msg.DMID = &targetID
		} else {
			msg.GroupID = &targetID
		}
		m.byKey[key] = msg
		m.created = append(m.created, msg)
		return msg, true, nil
	}

	msg := &domain.Message{
		ID:          uuid.New().String(),
		SenderID:    senderID,
		Content:     content,
		RequestHash: requestHash,
		CreatedAt:   time.Now().UTC(),
	}
	if targetType == domain.ConversationTypeDM {
		msg.DMID = &targetID
	} else {
		msg.GroupID = &targetID
	}
	m.created = append(m.created, msg)
	return msg, true, nil
}

func (m *mockMsgStoreRepo) FindByDMID(ctx context.Context, dmID uuid.UUID, before *domain.MessageCursor, limit int) (*domain.MessagePage, error) {
	return &domain.MessagePage{}, nil
}

func (m *mockMsgStoreRepo) FindByGroupID(ctx context.Context, groupID uuid.UUID, before *domain.MessageCursor, limit int) (*domain.MessagePage, error) {
	return &domain.MessagePage{}, nil
}

func (m *mockMsgStoreRepo) GetLatestByDMID(ctx context.Context, dmID uuid.UUID) (*domain.Message, error) {
	return nil, nil
}

func (m *mockMsgStoreRepo) GetLatestByGroupID(ctx context.Context, groupID uuid.UUID) (*domain.Message, error) {
	return nil, nil
}

type mockDMTargetRepo struct {
	isParticipant bool
	err           error
}

func (m *mockDMTargetRepo) IsParticipant(ctx context.Context, dmID, userID uuid.UUID) (bool, error) {
	return m.isParticipant, m.err
}

type mockGroupTargetRepo struct {
	isMember bool
	err      error
}

func (m *mockGroupTargetRepo) IsMember(ctx context.Context, groupID, userID uuid.UUID) (bool, error) {
	return m.isMember, m.err
}

type mockPublisher struct {
	published []*domain.MessageEvent
	err       error
}

func (m *mockPublisher) Publish(ctx context.Context, msg *domain.MessageEvent) (bool, error) {
	if m.err != nil {
		return false, m.err
	}
	m.published = append(m.published, msg)
	return false, nil // Not delivered locally
}

func TestService_Send_InvalidInputs(t *testing.T) {
	tests := []struct {
		name       string
		userID     uuid.UUID
		targetID   uuid.UUID
		targetType domain.ConversationType
		content    string
		wantErr    error
	}{
		{
			name:       "nil user ID",
			userID:     uuid.Nil,
			targetID:   uuid.New(),
			targetType: domain.ConversationTypeDM,
			content:    "hello",
			wantErr:    message.ErrInvalidMessage,
		},
		{
			name:       "nil target ID",
			userID:     uuid.New(),
			targetID:   uuid.Nil,
			targetType: domain.ConversationTypeDM,
			content:    "hello",
			wantErr:    message.ErrInvalidMessage,
		},
		{
			name:       "empty content",
			userID:     uuid.New(),
			targetID:   uuid.New(),
			targetType: domain.ConversationTypeGroup,
			content:    "",
			wantErr:    message.ErrInvalidMessage,
		},
		{
			name:       "whitespace only content",
			userID:     uuid.New(),
			targetID:   uuid.New(),
			targetType: domain.ConversationTypeGroup,
			content:    "   \t\n  ",
			wantErr:    message.ErrInvalidMessage,
		},
		{
			name:       "invalid target type",
			userID:     uuid.New(),
			targetID:   uuid.New(),
			targetType: domain.ConversationType("invalid"),
			content:    "hello",
			wantErr:    message.ErrInvalidTarget,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := message.NewService(
				newMockMsgStoreRepo(),
				&mockDMTargetRepo{isParticipant: true},
				&mockGroupTargetRepo{isMember: true},
				nil,
			)

			_, err := svc.Send(context.Background(), tt.userID, tt.targetID, tt.targetType, tt.content, "user", "")
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Send() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestService_Send_DM_And_Group_Success(t *testing.T) {
	repo := newMockMsgStoreRepo()
	pub := &mockPublisher{}
	svc := message.NewService(
		repo,
		&mockDMTargetRepo{isParticipant: true},
		&mockGroupTargetRepo{isMember: true},
		pub,
	)

	userID := uuid.New()
	dmID := uuid.New()
	dmEvent, err := svc.Send(context.Background(), userID, dmID, domain.ConversationTypeDM, "hello dm", "alice", "cid-1")
	if err != nil {
		t.Fatalf("Send DM error: %v", err)
	}
	if dmEvent.ConversationType != domain.ConversationTypeDM || dmEvent.Content != "hello dm" {
		t.Errorf("unexpected DM event: %+v", dmEvent)
	}

	groupID := uuid.New()
	grpEvent, err := svc.Send(context.Background(), userID, groupID, domain.ConversationTypeGroup, "hello group", "alice", "")
	if err != nil {
		t.Fatalf("Send Group error: %v", err)
	}
	if grpEvent.ConversationType != domain.ConversationTypeGroup || grpEvent.Content != "hello group" {
		t.Errorf("unexpected Group event: %+v", grpEvent)
	}
	if len(pub.published) != 2 {
		t.Errorf("published = %d, want 2", len(pub.published))
	}
}

func TestService_Send_Unauthorized(t *testing.T) {
	repo := newMockMsgStoreRepo()
	pub := &mockPublisher{}
	svc := message.NewService(
		repo,
		&mockDMTargetRepo{isParticipant: false},
		&mockGroupTargetRepo{isMember: false},
		pub,
	)

	if _, err := svc.Send(context.Background(), uuid.New(), uuid.New(), domain.ConversationTypeDM, "hi", "alice", "c1"); !errors.Is(err, message.ErrNotParticipant) {
		t.Errorf("DM unauthorized = %v, want ErrNotParticipant", err)
	}
	if _, err := svc.Send(context.Background(), uuid.New(), uuid.New(), domain.ConversationTypeGroup, "hi", "alice", "c2"); !errors.Is(err, message.ErrNotParticipant) {
		t.Errorf("Group unauthorized = %v, want ErrNotParticipant", err)
	}
	if len(repo.created) != 0 || len(pub.published) != 0 {
		t.Error("expected no message persisted or published")
	}
}

func TestService_Send_Idempotency(t *testing.T) {
	repo := newMockMsgStoreRepo()
	pub := &mockPublisher{}
	svc := message.NewService(
		repo,
		&mockDMTargetRepo{isParticipant: true},
		nil,
		pub,
	)

	userID := uuid.New()
	dmID := uuid.New()

	ev1, err := svc.Send(context.Background(), userID, dmID, domain.ConversationTypeDM, "hello", "alice", "key-1")
	if err != nil {
		t.Fatalf("first Send failed: %v", err)
	}

	// Same sender + same key + same payload -> returns original message without re-publishing
	ev2, err := svc.Send(context.Background(), userID, dmID, domain.ConversationTypeDM, "hello", "alice", "key-1")
	if err != nil {
		t.Fatalf("duplicate Send failed: %v", err)
	}
	if ev2.ID != ev1.ID {
		t.Errorf("duplicate ID = %s, want %s", ev2.ID, ev1.ID)
	}
	if len(repo.created) != 1 || len(pub.published) != 1 {
		t.Errorf("expected 1 created and 1 published, got %d, %d", len(repo.created), len(pub.published))
	}

	// Same sender + same key + different payload -> ErrHashMismatch
	if _, err := svc.Send(context.Background(), userID, dmID, domain.ConversationTypeDM, "different", "alice", "key-1"); !errors.Is(err, message.ErrHashMismatch) {
		t.Errorf("conflicting payload = %v, want ErrHashMismatch", err)
	}

	// Different sender + same key -> succeeds independently
	ev3, err := svc.Send(context.Background(), uuid.New(), dmID, domain.ConversationTypeDM, "hello", "bob", "key-1")
	if err != nil {
		t.Fatalf("different sender Send failed: %v", err)
	}
	if ev3.ID == ev1.ID {
		t.Error("expected distinct message ID for different sender")
	}
}

func TestService_Send_PublishFailureDoesNotFailSend(t *testing.T) {
	repo := newMockMsgStoreRepo()
	pub := &mockPublisher{err: errors.New("redis down")}
	svc := message.NewService(repo, &mockDMTargetRepo{isParticipant: true}, nil, pub)

	ev, err := svc.Send(context.Background(), uuid.New(), uuid.New(), domain.ConversationTypeDM, "hello", "alice", "key-pub-fail")
	if err != nil {
		t.Fatalf("Send should succeed even if publish fails: %v", err)
	}
	if ev == nil || ev.ID == "" {
		t.Error("expected valid event")
	}
}
