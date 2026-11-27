package message_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"

	"chat-v2/internal/domain"
	"chat-v2/internal/message"
	mongostorage "chat-v2/internal/storage/mongo"
	"chat-v2/internal/testutil"
)

var (
	testMongoURI    string
	testMongoDBName string
	mongoAvailable  bool
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	mc, err := testutil.StartMongo(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: mongodb unavailable, Mongo integration tests will be skipped: %v\n", err)
		os.Exit(m.Run())
	}

	mongoAvailable = true
	testMongoURI = mc.URI
	testMongoDBName = mc.DBName

	code := m.Run()

	_ = mc.Close(ctx)
	os.Exit(code)
}

func requireMongo(t *testing.T) {
	t.Helper()
	if !mongoAvailable {
		t.Skip("skipping: MongoDB not available (start Docker or set TEST_MONGO_URI)")
	}
}

func setupMongoRepo(t *testing.T) (*message.MongoRepository, *mongostorage.Client) {
	t.Helper()
	requireMongo(t)
	client := testutil.NewMongoClient(t, testMongoURI, testMongoDBName)
	repo := message.NewMongoRepository(client)
	if err := repo.EnsureIndexes(context.Background()); err != nil {
		t.Fatalf("EnsureIndexes() error: %v", err)
	}
	return repo, client
}

// --- Unit tests (no MongoDB required) ---

func TestMongoRepository_Create_Validation(t *testing.T) {
	repo := message.NewMongoRepository(nil)
	dmID := uuid.New()
	groupID := uuid.New()
	senderID := uuid.New()

	tests := []struct {
		name    string
		msg     *domain.Message
		wantErr error
	}{
		{
			name:    "nil message",
			msg:     nil,
			wantErr: message.ErrInvalidMessage,
		},
		{
			name:    "nil sender",
			msg:     &domain.Message{DMID: &dmID, SenderID: uuid.Nil, Content: "hi"},
			wantErr: message.ErrInvalidMessage,
		},
		{
			name:    "empty content",
			msg:     &domain.Message{DMID: &dmID, SenderID: senderID, Content: "   "},
			wantErr: message.ErrInvalidMessage,
		},
		{
			name:    "neither dm_id nor group_id set",
			msg:     &domain.Message{SenderID: senderID, Content: "hi"},
			wantErr: message.ErrInvalidMessageTarget,
		},
		{
			name:    "both dm_id and group_id set",
			msg:     &domain.Message{DMID: &dmID, GroupID: &groupID, SenderID: senderID, Content: "hi"},
			wantErr: message.ErrInvalidMessageTarget,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := repo.Create(context.Background(), tt.msg)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Create() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestDomainMessageCursor_EncodeDecode(t *testing.T) {
	orig := domain.MessageCursor{
		CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
		ID:        bson.NewObjectID().Hex(),
	}

	encoded := domain.EncodeMessageCursor(orig)
	if encoded == "" {
		t.Fatal("EncodeMessageCursor() returned empty string")
	}

	decoded, err := domain.DecodeMessageCursor(encoded)
	if err != nil {
		t.Fatalf("DecodeMessageCursor() error: %v", err)
	}
	if !decoded.CreatedAt.Equal(orig.CreatedAt) {
		t.Errorf("CreatedAt = %v, want %v", decoded.CreatedAt, orig.CreatedAt)
	}
	if decoded.ID != orig.ID {
		t.Errorf("ID = %q, want %q", decoded.ID, orig.ID)
	}
}

func TestDomainMessageCursor_DecodeInvalid(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty", ""},
		{"invalid base64", "!!!bad!!!"},
		{"invalid json", "aGVsbG8="},
		{"missing id", "eyJjcmVhdGVkX2F0IjoiMjAyNi0xMS0yN1QxMDowMDowMFoifQ=="},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := domain.DecodeMessageCursor(tt.input)
			if !errors.Is(err, domain.ErrInvalidCursor) {
				t.Errorf("DecodeMessageCursor(%q) error = %v, want ErrInvalidCursor", tt.input, err)
			}
		})
	}
}

// --- Integration tests (require MongoDB via Testcontainers or TEST_MONGO_URI) ---

func TestMongoRepository_DM_CreateAndPaginate(t *testing.T) {
	repo, _ := setupMongoRepo(t)
	ctx := context.Background()

	dmID := uuid.New()
	senderID := uuid.New()

	for i := 1; i <= 5; i++ {
		msg := &domain.Message{
			DMID:     &dmID,
			SenderID: senderID,
			Content:  fmt.Sprintf("msg-%d", i),
		}
		if err := repo.Create(ctx, msg); err != nil {
			t.Fatalf("Create(%d) error: %v", i, err)
		}
		if msg.ID == "" {
			t.Fatalf("Create(%d) did not populate msg.ID", i)
		}
		time.Sleep(5 * time.Millisecond) // ensure distinct millisecond created_at ordering
	}

	// Page 1: newest 2 messages, returned oldest-first: [msg-4, msg-5]
	page1, err := repo.FindByDMID(ctx, dmID, nil, 2)
	if err != nil {
		t.Fatalf("FindByDMID(page1) error: %v", err)
	}
	if !page1.HasMore || len(page1.Messages) != 2 {
		t.Fatalf("page1 = (len=%d, hasMore=%v), want (2, true)", len(page1.Messages), page1.HasMore)
	}
	if page1.Messages[0].Content != "msg-4" || page1.Messages[1].Content != "msg-5" {
		t.Errorf("page1 contents = [%s, %s], want [msg-4, msg-5]", page1.Messages[0].Content, page1.Messages[1].Content)
	}

	cursor1, err := domain.DecodeMessageCursor(page1.NextCursor)
	if err != nil {
		t.Fatalf("DecodeMessageCursor(page1) error: %v", err)
	}

	// Page 2: [msg-2, msg-3]
	page2, err := repo.FindByDMID(ctx, dmID, cursor1, 2)
	if err != nil {
		t.Fatalf("FindByDMID(page2) error: %v", err)
	}
	if !page2.HasMore || len(page2.Messages) != 2 {
		t.Fatalf("page2 = (len=%d, hasMore=%v), want (2, true)", len(page2.Messages), page2.HasMore)
	}
	if page2.Messages[0].Content != "msg-2" || page2.Messages[1].Content != "msg-3" {
		t.Errorf("page2 contents = [%s, %s], want [msg-2, msg-3]", page2.Messages[0].Content, page2.Messages[1].Content)
	}

	cursor2, err := domain.DecodeMessageCursor(page2.NextCursor)
	if err != nil {
		t.Fatalf("DecodeMessageCursor(page2) error: %v", err)
	}

	// Page 3: [msg-1], no more pages
	page3, err := repo.FindByDMID(ctx, dmID, cursor2, 2)
	if err != nil {
		t.Fatalf("FindByDMID(page3) error: %v", err)
	}
	if page3.HasMore || len(page3.Messages) != 1 || page3.Messages[0].Content != "msg-1" {
		t.Errorf("page3 unexpected: %+v", page3)
	}
}

func TestMongoRepository_SameTimestampCursorTieBreak(t *testing.T) {
	repo, client := setupMongoRepo(t)
	ctx := context.Background()

	dmID := uuid.New()
	senderID := uuid.New()
	sharedTime := time.Now().UTC().Truncate(time.Millisecond)

	coll := client.Collection(&message.MongoMessage{})
	for i := 1; i <= 3; i++ {
		doc := &message.MongoMessage{
			DMID:     &dmID,
			SenderID: senderID,
			Content:  fmt.Sprintf("tie-%d", i),
		}
		doc.CreatedAt = sharedTime
		doc.UpdatedAt = sharedTime
		if _, err := coll.InsertOne(ctx, doc); err != nil {
			t.Fatalf("InsertOne(%d) error: %v", i, err)
		}
	}

	p1, err := repo.FindByDMID(ctx, dmID, nil, 2)
	if err != nil {
		t.Fatalf("FindByDMID(p1) error: %v", err)
	}
	if len(p1.Messages) != 2 || !p1.HasMore {
		t.Fatalf("p1 unexpected: len=%d hasMore=%v", len(p1.Messages), p1.HasMore)
	}

	c1, err := domain.DecodeMessageCursor(p1.NextCursor)
	if err != nil {
		t.Fatalf("DecodeMessageCursor() error: %v", err)
	}

	p2, err := repo.FindByDMID(ctx, dmID, c1, 2)
	if err != nil {
		t.Fatalf("FindByDMID(p2) error: %v", err)
	}
	if len(p2.Messages) != 1 || p2.HasMore {
		t.Fatalf("p2 unexpected: len=%d hasMore=%v", len(p2.Messages), p2.HasMore)
	}
	if p2.Messages[0].ID == p1.Messages[0].ID || p2.Messages[0].ID == p1.Messages[1].ID {
		t.Errorf("tie-break cursor returned duplicate message %q", p2.Messages[0].ID)
	}
}

func TestMongoRepository_GroupIsolationAndLatest(t *testing.T) {
	repo, _ := setupMongoRepo(t)
	ctx := context.Background()

	dmID := uuid.New()
	groupID := uuid.New()
	senderID := uuid.New()

	// Empty conversation returns (nil, nil)
	latestEmpty, err := repo.GetLatestByGroupID(ctx, groupID)
	if err != nil || latestEmpty != nil {
		t.Fatalf("expected (nil, nil) for empty group, got (%+v, %v)", latestEmpty, err)
	}

	if err := repo.Create(ctx, &domain.Message{DMID: &dmID, SenderID: senderID, Content: "dm-only"}); err != nil {
		t.Fatalf("Create DM error: %v", err)
	}
	if err := repo.Create(ctx, &domain.Message{GroupID: &groupID, SenderID: senderID, Content: "group-1"}); err != nil {
		t.Fatalf("Create group-1 error: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := repo.Create(ctx, &domain.Message{GroupID: &groupID, SenderID: senderID, Content: "group-2"}); err != nil {
		t.Fatalf("Create group-2 error: %v", err)
	}

	groupPage, err := repo.FindByGroupID(ctx, groupID, nil, 10)
	if err != nil {
		t.Fatalf("FindByGroupID() error: %v", err)
	}
	if len(groupPage.Messages) != 2 {
		t.Fatalf("group messages len = %d, want 2", len(groupPage.Messages))
	}

	latest, err := repo.GetLatestByGroupID(ctx, groupID)
	if err != nil {
		t.Fatalf("GetLatestByGroupID() error: %v", err)
	}
	if latest == nil || latest.Content != "group-2" {
		t.Errorf("GetLatestByGroupID() = %+v, want group-2", latest)
	}
}
