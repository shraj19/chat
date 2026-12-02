package message_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain"
	"chat-v2/internal/domain/ent"
	"chat-v2/internal/domain/ent/directconversation"
	"chat-v2/internal/message"
	"chat-v2/internal/testutil"
)

var (
	testDSN     string
	dbAvailable bool
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	pg, err := testutil.StartPostgres(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: postgres unavailable, DB tests will be skipped: %v\n", err)
		os.Exit(m.Run())
	}
	dbAvailable = true
	testDSN = pg.DSN
	defer pg.Close(ctx)

	os.Exit(m.Run())
}

func setupPostgresRepo(t *testing.T) (*message.PostgresRepository, *ent.Client) {
	t.Helper()
	if !dbAvailable {
		t.Skip("skipping test: postgres unavailable")
	}
	client := testutil.NewEntClient(t, testDSN)
	t.Cleanup(func() {
		_ = testutil.CleanupEntData(context.Background(), client)
	})
	return message.NewPostgresRepository(client), client
}

func createTestUser(t *testing.T, client *ent.Client, prefix string) *ent.User {
	t.Helper()
	uid := uuid.New()
	u, err := client.User.Create().
		SetID(uid).
		SetUsername(fmt.Sprintf("%s_%s", prefix, uid.String()[:8])).
		SetEmail(fmt.Sprintf("%s_%s@example.com", prefix, uid.String()[:8])).
		SetPasswordHash("hashed").
		Save(context.Background())
	if err != nil {
		t.Fatalf("create user failed: %v", err)
	}
	return u
}

func TestPostgresRepository_ValidationErrors(t *testing.T) {
	repo := message.NewPostgresRepository(nil)
	ctx := context.Background()
	id := uuid.New()

	if err := repo.Create(ctx, nil); !errors.Is(err, message.ErrInvalidMessage) {
		t.Errorf("nil msg = %v, want ErrInvalidMessage", err)
	}
	if err := repo.Create(ctx, &domain.Message{SenderID: id, Content: "hi"}); !errors.Is(err, message.ErrInvalidMessageTarget) {
		t.Errorf("missing target = %v, want ErrInvalidMessageTarget", err)
	}
	if err := repo.Create(ctx, &domain.Message{SenderID: id, DMID: &id, GroupID: &id, Content: "hi"}); !errors.Is(err, message.ErrInvalidMessageTarget) {
		t.Errorf("both targets = %v, want ErrInvalidMessageTarget", err)
	}
	if _, err := repo.FindByDMID(ctx, uuid.Nil, nil, 10); !errors.Is(err, message.ErrInvalidMessageTarget) {
		t.Errorf("nil dmID = %v, want ErrInvalidMessageTarget", err)
	}
	if _, err := repo.FindByDMID(ctx, id, &domain.MessageCursor{ID: "not-a-uuid", CreatedAt: time.Now()}, 10); !errors.Is(err, message.ErrInvalidCursor) {
		t.Errorf("invalid cursor = %v, want ErrInvalidCursor", err)
	}
	if _, err := repo.GetLatestByGroupID(ctx, uuid.Nil); !errors.Is(err, message.ErrInvalidMessageTarget) {
		t.Errorf("nil groupID = %v, want ErrInvalidMessageTarget", err)
	}
}

func TestPostgresRepository_PaginationAndOrdering(t *testing.T) {
	repo, client := setupPostgresRepo(t)
	ctx := context.Background()

	u1 := createTestUser(t, client, "u1")
	dmID := uuid.New()
	groupID := uuid.New()

	// Empty history
	emptyPage, err := repo.FindByDMID(ctx, dmID, nil, 10)
	if err != nil || len(emptyPage.Messages) != 0 || emptyPage.HasMore {
		t.Fatalf("expected empty page, got %+v (err=%v)", emptyPage, err)
	}

	// Insert 5 DM messages (including identical timestamps)
	ts := time.Now().UTC().Truncate(time.Millisecond)
	for i := range 5 {
		_, err := client.Message.Create().
			SetDmID(dmID).
			SetSenderID(u1.ID).
			SetContent(fmt.Sprintf("msg-%d", i)).
			SetCreatedAt(ts).
			Save(ctx)
		if err != nil {
			t.Fatalf("seed message %d failed: %v", i, err)
		}
	}

	// Insert 1 group message to verify DM/group isolation
	if err := repo.Create(ctx, &domain.Message{
		GroupID:  &groupID,
		SenderID: u1.ID,
		Content:  "group-only",
	}); err != nil {
		t.Fatalf("create group message failed: %v", err)
	}

	page1, err := repo.FindByDMID(ctx, dmID, nil, 3)
	if err != nil {
		t.Fatalf("FindByDMID page1 failed: %v", err)
	}
	if len(page1.Messages) != 3 || !page1.HasMore || page1.NextCursor == "" {
		t.Fatalf("unexpected page1: len=%d hasMore=%v cursor=%q", len(page1.Messages), page1.HasMore, page1.NextCursor)
	}

	cursor, err := domain.DecodeMessageCursor(page1.NextCursor)
	if err != nil {
		t.Fatalf("DecodeMessageCursor failed: %v", err)
	}
	page2, err := repo.FindByDMID(ctx, dmID, cursor, 3)
	if err != nil {
		t.Fatalf("FindByDMID page2 failed: %v", err)
	}
	if len(page2.Messages) != 2 || page2.HasMore {
		t.Fatalf("unexpected page2: len=%d hasMore=%v", len(page2.Messages), page2.HasMore)
	}

	latest, err := repo.GetLatestByGroupID(ctx, groupID)
	if err != nil || latest == nil || latest.Content != "group-only" {
		t.Fatalf("GetLatestByGroupID = (%+v, %v), want 'group-only'", latest, err)
	}
}

func TestPostgresRepository_IdempotencyAndTransaction(t *testing.T) {
	repo, client := setupPostgresRepo(t)
	ctx := context.Background()

	u1 := createTestUser(t, client, "u1")
	u2 := createTestUser(t, client, "u2")
	dmConv, err := client.DirectConversation.Create().
		SetChatType(directconversation.ChatTypeDm).
		SetUser1ID(u1.ID).
		SetUser2ID(u2.ID).
		Save(ctx)
	if err != nil {
		t.Fatalf("create DM failed: %v", err)
	}

	// Concurrent requests with same (sender_id, client_msg_id)
	var wg sync.WaitGroup
	ids := make([]string, 5)
	for i := range 5 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			msg, _, err := repo.CreateIdempotentWithMetadata(
				ctx, u1.ID, dmConv.ID, domain.ConversationTypeDM, "hello", "concurrent-key", "hash-1",
			)
			if err != nil {
				t.Errorf("concurrent create %d failed: %v", idx, err)
				return
			}
			ids[idx] = msg.ID
		}(i)
	}
	wg.Wait()

	for i := 1; i < len(ids); i++ {
		if ids[i] != ids[0] {
			t.Errorf("expected same message ID across concurrent requests, got %s vs %s", ids[i], ids[0])
		}
	}

	// Null idempotency keys do not collide
	m1, isNew1, err := repo.CreateIdempotentWithMetadata(ctx, u1.ID, dmConv.ID, domain.ConversationTypeDM, "no-key-1", "", "")
	m2, isNew2, err2 := repo.CreateIdempotentWithMetadata(ctx, u1.ID, dmConv.ID, domain.ConversationTypeDM, "no-key-2", "", "")
	if err != nil || err2 != nil || !isNew1 || !isNew2 || m1.ID == m2.ID {
		t.Fatalf("null client_msg_id collision: m1=%v m2=%v err1=%v err2=%v", m1, m2, err, err2)
	}

	// Failed metadata update (non-existent DM) rolls back message insertion
	badDM := uuid.New()
	if _, _, err := repo.CreateIdempotentWithMetadata(ctx, u1.ID, badDM, domain.ConversationTypeDM, "rollback", "rollback-key", "h"); err == nil {
		t.Fatal("expected error for non-existent DM")
	}
	if _, err := repo.GetByClientMsgID(ctx, u1.ID, "rollback-key"); !ent.IsNotFound(err) {
		t.Errorf("expected message insertion to be rolled back, got err=%v", err)
	}
}
