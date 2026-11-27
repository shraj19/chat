package message_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/message"
)

// --- Mock Implementations ---

type mockParticipantChecker struct {
	isParticipant bool
	err           error
}

func (m *mockParticipantChecker) IsParticipant(ctx context.Context, conversationID, userID uuid.UUID) (bool, error) {
	return m.isParticipant, m.err
}

type mockPublisher struct {
	published []*message.OutMessage
	err       error
}

func (m *mockPublisher) Publish(ctx context.Context, msg *message.OutMessage) error {
	if m.err != nil {
		return m.err
	}
	m.published = append(m.published, msg)
	return nil
}

type mockMessageCreator struct {
	created int
	err     error
}

func (m *mockMessageCreator) Create(ctx context.Context, conversationID, senderID uuid.UUID, content string) (*ent.Message, error) {
	if m.err != nil {
		return nil, m.err
	}
	m.created++
	return &ent.Message{
		ID:             uuid.New(),
		ConversationID: conversationID,
		SenderID:       senderID,
		Content:        content,
		CreatedAt:      time.Now(),
	}, nil
}

type mockDedupChecker struct {
	isDup bool
	err   error
}

func (m *mockDedupChecker) IsDuplicate(ctx context.Context, clientID string) (bool, error) {
	return m.isDup, m.err
}

type mockMessageRepo struct {
	messages map[uuid.UUID]*mockMessage
	err      error
}

type mockMessage struct {
	ID             uuid.UUID
	ConversationID uuid.UUID
	SenderID       uuid.UUID
	Content        string
	CreatedAt      time.Time
}

func newMockRepo() *mockMessageRepo {
	return &mockMessageRepo{
		messages: make(map[uuid.UUID]*mockMessage),
	}
}

func (m *mockMessageRepo) Create(ctx context.Context, conversationID, senderID uuid.UUID, content string) (*mockMessage, error) {
	if m.err != nil {
		return nil, m.err
	}
	msg := &mockMessage{
		ID:             uuid.New(),
		ConversationID: conversationID,
		SenderID:       senderID,
		Content:        content,
		CreatedAt:      time.Now(),
	}
	m.messages[msg.ID] = msg
	return msg, nil
}

// --- Tests ---

func TestService_Create_InvalidInputs(t *testing.T) {
	tests := []struct {
		name           string
		userID         uuid.UUID
		conversationID uuid.UUID
		content        string
		wantErr        error
	}{
		{
			name:           "nil user ID",
			userID:         uuid.Nil,
			conversationID: uuid.New(),
			content:        "hello",
			wantErr:        message.ErrInvalidMessage,
		},
		{
			name:           "nil conversation ID",
			userID:         uuid.New(),
			conversationID: uuid.Nil,
			content:        "hello",
			wantErr:        message.ErrInvalidMessage,
		},
		{
			name:           "empty content",
			userID:         uuid.New(),
			conversationID: uuid.New(),
			content:        "",
			wantErr:        message.ErrInvalidMessage,
		},
		{
			name:           "whitespace only content",
			userID:         uuid.New(),
			conversationID: uuid.New(),
			content:        "   \t\n  ",
			wantErr:        message.ErrInvalidMessage,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Service with mock dependencies — validation should fail before using them
			svc := message.NewService(
				&mockMessageCreator{},
				&mockParticipantChecker{isParticipant: true},
				nil,
				nil,
			)

			_, err := svc.Create(context.Background(), tt.userID, tt.conversationID, tt.content, "user", "")
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Create() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestService_Create_Success(t *testing.T) {
	pub := &mockPublisher{}
	creator := &mockMessageCreator{}
	svc := message.NewService(
		creator,
		&mockParticipantChecker{isParticipant: true},
		pub,
		&mockDedupChecker{isDup: false},
	)

	userID := uuid.New()
	convID := uuid.New()
	out, err := svc.Create(context.Background(), userID, convID, "hello", "alice", "cid-1")
	if err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	if creator.created != 1 {
		t.Errorf("creator.created = %d, want 1", creator.created)
	}
	if len(pub.published) != 1 || pub.published[0].ID != out.ID {
		t.Errorf("expected 1 published message matching output ID")
	}
	if out.SenderUsername != "alice" || out.Content != "hello" {
		t.Errorf("unexpected out message: %+v", out)
	}
}

func TestService_Create_NotParticipant(t *testing.T) {
	pub := &mockPublisher{}
	creator := &mockMessageCreator{}
	svc := message.NewService(
		creator,
		&mockParticipantChecker{isParticipant: false},
		pub,
		nil,
	)

	_, err := svc.Create(context.Background(), uuid.New(), uuid.New(), "hello", "alice", "")
	if !errors.Is(err, message.ErrNotParticipant) {
		t.Errorf("Create() error = %v, want ErrNotParticipant", err)
	}
	if creator.created != 0 || len(pub.published) != 0 {
		t.Errorf("expected no DB create or publish for non-participant")
	}
}

func TestService_Create_DuplicateClientID(t *testing.T) {
	pub := &mockPublisher{}
	creator := &mockMessageCreator{}
	svc := message.NewService(
		creator,
		&mockParticipantChecker{isParticipant: true},
		pub,
		&mockDedupChecker{isDup: true},
	)

	_, err := svc.Create(context.Background(), uuid.New(), uuid.New(), "hello", "alice", "dup-1")
	if !errors.Is(err, message.ErrDuplicateMessage) {
		t.Errorf("Create() error = %v, want ErrDuplicateMessage", err)
	}
	if creator.created != 0 || len(pub.published) != 0 {
		t.Errorf("expected no DB create or publish for duplicate client_id")
	}
}

func TestService_Create_PublisherErrorDoesNotFailPersistence(t *testing.T) {
	svc := message.NewService(
		&mockMessageCreator{},
		&mockParticipantChecker{isParticipant: true},
		&mockPublisher{err: errors.New("redis down")},
		nil,
	)

	out, err := svc.Create(context.Background(), uuid.New(), uuid.New(), "hello", "alice", "")
	if err != nil {
		t.Fatalf("Create() should succeed when publish fails, got error: %v", err)
	}
	if out == nil || out.Content != "hello" {
		t.Errorf("unexpected out message: %+v", out)
	}
}

func TestCachedService_Create_WritesThroughToCache(t *testing.T) {
	memCache := message.NewMemoryCache(5 * time.Minute)
	svc := message.NewService(
		&mockMessageCreator{},
		&mockParticipantChecker{isParticipant: true},
		&mockPublisher{},
		nil,
	)
	cached := message.NewCachedService(svc, memCache)

	convID := uuid.New()
	userID := uuid.New()
	out, err := cached.Create(context.Background(), userID, convID, "cached msg", "alice", "")
	if err != nil {
		t.Fatalf("CachedService.Create() error: %v", err)
	}

	got, err := memCache.GetRecent(context.Background(), convID)
	if err != nil {
		t.Fatalf("GetRecent() error: %v", err)
	}
	if len(got) != 1 || got[0].ID != out.ID {
		t.Errorf("expected cached message ID %v, got %+v", out.ID, got)
	}
}

func TestOutMessage_Fields(t *testing.T) {
	// Verify OutMessage struct is correctly populated
	now := time.Now()
	msg := &message.OutMessage{
		Type:           "message",
		ID:             uuid.New(),
		SenderID:       uuid.New(),
		SenderUsername: "alice",
		ConversationID: uuid.New(),
		Content:        "hello world",
		CreatedAt:      now,
	}

	if msg.Type != "message" {
		t.Errorf("Type = %q, want %q", msg.Type, "message")
	}
	if msg.SenderUsername != "alice" {
		t.Errorf("SenderUsername = %q, want %q", msg.SenderUsername, "alice")
	}
	if msg.Content != "hello world" {
		t.Errorf("Content = %q, want %q", msg.Content, "hello world")
	}
}

func TestCursor_EncodeDecode(t *testing.T) {
	original := message.Cursor{
		CreatedAt: time.Now().Truncate(time.Millisecond), // JSON loses nanoseconds
		ID:        uuid.New(),
	}

	encoded := message.EncodeCursor(original)
	if encoded == "" {
		t.Fatal("EncodeCursor returned empty string")
	}

	decoded, err := message.DecodeCursor(encoded)
	if err != nil {
		t.Fatalf("DecodeCursor error: %v", err)
	}

	if !decoded.CreatedAt.Equal(original.CreatedAt) {
		t.Errorf("CreatedAt = %v, want %v", decoded.CreatedAt, original.CreatedAt)
	}
	if decoded.ID != original.ID {
		t.Errorf("ID = %v, want %v", decoded.ID, original.ID)
	}
}

func TestCursor_DecodeInvalid(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty string", ""},
		{"not base64", "!!!invalid!!!"},
		{"valid base64, invalid json", "aGVsbG8gd29ybGQ="}, // "hello world"
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := message.DecodeCursor(tt.input)
			if err == nil {
				t.Error("DecodeCursor() expected error, got nil")
			}
		})
	}
}

func TestErrors(t *testing.T) {
	// Verify error values are distinct and have meaningful messages
	errors := []error{
		message.ErrNotParticipant,
		message.ErrInvalidMessage,
		message.ErrDuplicateMessage,
	}

	seen := make(map[string]bool)
	for _, err := range errors {
		msg := err.Error()
		if msg == "" {
			t.Errorf("Error %v has empty message", err)
		}
		if seen[msg] {
			t.Errorf("Duplicate error message: %q", msg)
		}
		seen[msg] = true
	}
}
