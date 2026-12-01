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

type mockDomainMsgRepo struct {
	created []*domain.Message
	err     error
}

func (m *mockDomainMsgRepo) Create(ctx context.Context, msg *domain.Message) error {
	if m.err != nil {
		return m.err
	}
	msg.ID = uuid.New().String()
	msg.CreatedAt = time.Now().UTC()
	m.created = append(m.created, msg)
	return nil
}

func (m *mockDomainMsgRepo) FindByDMID(ctx context.Context, dmID uuid.UUID, before *domain.MessageCursor, limit int) (*domain.MessagePage, error) {
	return &domain.MessagePage{}, nil
}

func (m *mockDomainMsgRepo) FindByGroupID(ctx context.Context, groupID uuid.UUID, before *domain.MessageCursor, limit int) (*domain.MessagePage, error) {
	return &domain.MessagePage{}, nil
}

func (m *mockDomainMsgRepo) GetLatestByDMID(ctx context.Context, dmID uuid.UUID) (*domain.Message, error) {
	return nil, nil
}

func (m *mockDomainMsgRepo) GetLatestByGroupID(ctx context.Context, groupID uuid.UUID) (*domain.Message, error) {
	return nil, nil
}

type mockDMTargetRepo struct {
	isParticipant bool
	err           error
	updatedCount  int
}

func (m *mockDMTargetRepo) IsParticipant(ctx context.Context, dmID, userID uuid.UUID) (bool, error) {
	return m.isParticipant, m.err
}

func (m *mockDMTargetRepo) UpdateLastMessage(ctx context.Context, dmID, senderID uuid.UUID, content string, at time.Time) error {
	m.updatedCount++
	return nil
}

type mockGroupTargetRepo struct {
	isMember     bool
	err          error
	updatedCount int
}

func (m *mockGroupTargetRepo) IsMember(ctx context.Context, groupID, userID uuid.UUID) (bool, error) {
	return m.isMember, m.err
}

func (m *mockGroupTargetRepo) UpdateLastMessage(ctx context.Context, groupID, senderID uuid.UUID, content string, at time.Time) error {
	m.updatedCount++
	return nil
}

type mockPublisher struct {
	published []*domain.MessageEvent
	err       error
}

func (m *mockPublisher) Publish(ctx context.Context, msg *domain.MessageEvent) error {
	if m.err != nil {
		return m.err
	}
	m.published = append(m.published, msg)
	return nil
}

type mockDedupChecker struct {
	isDup bool
	err   error
}

func (m *mockDedupChecker) IsDuplicate(ctx context.Context, userID, clientMsgID string) (bool, error) {
	return m.isDup, m.err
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
				&mockDomainMsgRepo{},
				&mockDMTargetRepo{isParticipant: true},
				&mockGroupTargetRepo{isMember: true},
				nil,
				nil,
			)

			_, err := svc.Send(context.Background(), tt.userID, tt.targetID, tt.targetType, tt.content, "user", "")
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Send() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestService_Send_DM_Success(t *testing.T) {
	repo := &mockDomainMsgRepo{}
	dmRepo := &mockDMTargetRepo{isParticipant: true}
	groupRepo := &mockGroupTargetRepo{}
	pub := &mockPublisher{}

	svc := message.NewService(repo, dmRepo, groupRepo, pub, &mockDedupChecker{isDup: false})

	userID := uuid.New()
	dmID := uuid.New()
	event, err := svc.Send(context.Background(), userID, dmID, domain.ConversationTypeDM, "hello dm", "alice", "cid-1")
	if err != nil {
		t.Fatalf("Send() error: %v", err)
	}
	if len(repo.created) != 1 || repo.created[0].DMID == nil || *repo.created[0].DMID != dmID || repo.created[0].GroupID != nil {
		t.Fatalf("unexpected persisted message: %+v", repo.created)
	}
	if dmRepo.updatedCount != 1 || groupRepo.updatedCount != 0 {
		t.Errorf("expected dmRepo.updatedCount=1, groupRepo.updatedCount=0; got %d, %d", dmRepo.updatedCount, groupRepo.updatedCount)
	}
	if len(pub.published) != 1 || pub.published[0].ConversationType != domain.ConversationTypeDM || pub.published[0].ID != event.ID {
		t.Errorf("expected 1 published DM event, got %+v", pub.published)
	}
}

func TestService_Send_Group_Success(t *testing.T) {
	repo := &mockDomainMsgRepo{}
	dmRepo := &mockDMTargetRepo{}
	groupRepo := &mockGroupTargetRepo{isMember: true}
	pub := &mockPublisher{}

	svc := message.NewService(repo, dmRepo, groupRepo, pub, nil)

	userID := uuid.New()
	groupID := uuid.New()
	event, err := svc.Send(context.Background(), userID, groupID, domain.ConversationTypeGroup, "hello group", "bob", "")
	if err != nil {
		t.Fatalf("Send() error: %v", err)
	}
	if len(repo.created) != 1 || repo.created[0].GroupID == nil || *repo.created[0].GroupID != groupID || repo.created[0].DMID != nil {
		t.Fatalf("unexpected persisted message: %+v", repo.created)
	}
	if groupRepo.updatedCount != 1 || dmRepo.updatedCount != 0 {
		t.Errorf("expected groupRepo.updatedCount=1, dmRepo.updatedCount=0; got %d, %d", groupRepo.updatedCount, dmRepo.updatedCount)
	}
	if len(pub.published) != 1 || pub.published[0].ConversationType != domain.ConversationTypeGroup || pub.published[0].ID != event.ID {
		t.Errorf("expected 1 published group event, got %+v", pub.published)
	}
}

func TestService_Send_Unauthorized(t *testing.T) {
	t.Run("DM non-participant", func(t *testing.T) {
		repo := &mockDomainMsgRepo{}
		pub := &mockPublisher{}
		svc := message.NewService(repo, &mockDMTargetRepo{isParticipant: false}, nil, pub, nil)

		_, err := svc.Send(context.Background(), uuid.New(), uuid.New(), domain.ConversationTypeDM, "hello", "alice", "")
		if !errors.Is(err, message.ErrNotParticipant) {
			t.Errorf("expected ErrNotParticipant, got %v", err)
		}
		if len(repo.created) != 0 || len(pub.published) != 0 {
			t.Error("expected no message persisted or published")
		}
	})

	t.Run("Group non-member", func(t *testing.T) {
		repo := &mockDomainMsgRepo{}
		pub := &mockPublisher{}
		svc := message.NewService(repo, nil, &mockGroupTargetRepo{isMember: false}, pub, nil)

		_, err := svc.Send(context.Background(), uuid.New(), uuid.New(), domain.ConversationTypeGroup, "hello", "alice", "")
		if !errors.Is(err, message.ErrNotParticipant) {
			t.Errorf("expected ErrNotParticipant, got %v", err)
		}
		if len(repo.created) != 0 || len(pub.published) != 0 {
			t.Error("expected no message persisted or published")
		}
	})
}

func TestService_Send_Duplicate(t *testing.T) {
	repo := &mockDomainMsgRepo{}
	pub := &mockPublisher{}
	svc := message.NewService(repo, &mockDMTargetRepo{isParticipant: true}, nil, pub, &mockDedupChecker{isDup: true})

	_, err := svc.Send(context.Background(), uuid.New(), uuid.New(), domain.ConversationTypeDM, "hello", "alice", "dup-id")
	if !errors.Is(err, message.ErrDuplicateMessage) {
		t.Errorf("expected ErrDuplicateMessage, got %v", err)
	}
	if len(repo.created) != 0 || len(pub.published) != 0 {
		t.Error("expected no message persisted or published for duplicate")
	}
}

func TestCachedService_Send(t *testing.T) {
	repo := &mockDomainMsgRepo{}
	dmRepo := &mockDMTargetRepo{isParticipant: true}
	pub := &mockPublisher{}
	svc := message.NewService(repo, dmRepo, nil, pub, nil)
	cached := message.NewCachedService(svc, message.NewMemoryCache(time.Minute))

	event, err := cached.Send(context.Background(), uuid.New(), uuid.New(), domain.ConversationTypeDM, "cached hello", "alice", "")
	if err != nil {
		t.Fatalf("CachedService.Send() error: %v", err)
	}
	if event.Content != "cached hello" {
		t.Errorf("expected content 'cached hello', got %q", event.Content)
	}
}
