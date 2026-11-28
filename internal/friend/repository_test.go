package friend

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/domain/ent/friendrequest"
	"chat-v2/internal/testutil"
)

var testDSN string
var dbAvailable bool

func TestMain(m *testing.M) {
	ctx := context.Background()

	pg, err := testutil.StartPostgres(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: postgres unavailable, DB tests will be skipped: %v\n", err)
		os.Exit(m.Run())
	}

	dbAvailable = true
	testDSN = pg.DSN

	code := m.Run()
	_ = pg.Close(ctx)
	os.Exit(code)
}

func requireDB(t *testing.T) {
	t.Helper()
	if !dbAvailable {
		t.Skip("skipping test: postgres unavailable")
	}
}

func setupRepo(t *testing.T) (*Repository, *ent.Client) {
	t.Helper()
	requireDB(t)

	client := testutil.NewEntClient(t, testDSN)
	repo := NewRepository(client)

	t.Cleanup(func() {
		testutil.CleanupEntData(context.Background(), client)
	})

	return repo, client
}

func createTestUser(t *testing.T, client *ent.Client, prefix string) *ent.User {
	t.Helper()
	uid := uuid.New()
	u, err := client.User.Create().
		SetID(uid).
		SetUsername(fmt.Sprintf("%s_%s", prefix, uid.String()[:8])).
		SetEmail(fmt.Sprintf("%s_%s@example.com", prefix, uid.String()[:8])).
		SetPasswordHash("hashed_password").
		Save(context.Background())
	if err != nil {
		t.Fatalf("failed to seed user: %v", err)
	}
	return u
}

// --- Pure Validation Tests (No DB required) ---

func TestRepository_ValidationErrors(t *testing.T) {
	repo := NewRepository(nil)
	ctx := context.Background()
	validID := uuid.New()

	if _, err := repo.CreateRequest(ctx, uuid.Nil, validID, "direct"); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
	if _, err := repo.CreateRequest(ctx, validID, validID, "direct"); !errors.Is(err, ErrSelfFriendRequest) {
		t.Errorf("expected ErrSelfFriendRequest, got %v", err)
	}
	if _, err := repo.CreateRequest(ctx, validID, uuid.New(), "search"); !errors.Is(err, ErrInvalidSource) {
		t.Errorf("expected ErrInvalidSource, got %v", err)
	}
	if _, err := repo.AcceptRequest(ctx, uuid.Nil); !errors.Is(err, ErrInvalidRequestID) {
		t.Errorf("expected ErrInvalidRequestID, got %v", err)
	}
	if _, err := repo.ListPending(ctx, uuid.Nil); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
	if _, err := repo.ListFriends(ctx, uuid.Nil); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
}

// --- Integration Tests (Requires Postgres) ---

func TestFriendWorkflow_RequestAcceptAndList(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	alice := createTestUser(t, client, "alice")
	bob := createTestUser(t, client, "bob")
	charlie := createTestUser(t, client, "charlie")

	// 1. Alice sends request to Bob; Charlie also sends request to Bob
	reqAB, err := repo.CreateRequest(ctx, alice.ID, bob.ID, "direct")
	if err != nil {
		t.Fatalf("CreateRequest failed: %v", err)
	}
	if reqAB.Status != friendrequest.StatusPending {
		t.Errorf("expected status pending, got %s", reqAB.Status)
	}

	// Duplicate reverse request returns existing pending request
	reqDup, err := repo.CreateRequest(ctx, bob.ID, alice.ID, "direct")
	if err != nil {
		t.Fatalf("reverse CreateRequest failed: %v", err)
	}
	if reqDup.ID != reqAB.ID {
		t.Errorf("expected existing request ID %s, got %s", reqAB.ID, reqDup.ID)
	}

	_, err = repo.CreateRequest(ctx, charlie.ID, bob.ID, "group")
	if err != nil {
		t.Fatalf("CreateRequest Charlie->Bob failed: %v", err)
	}

	// 2. Bob sees 2 incoming pending requests; Alice sees 0 incoming
	bobPending, err := repo.ListPending(ctx, bob.ID)
	if err != nil {
		t.Fatalf("ListPending Bob failed: %v", err)
	}
	if len(bobPending) != 2 {
		t.Fatalf("expected 2 pending requests for Bob, got %d", len(bobPending))
	}

	alicePending, err := repo.ListPending(ctx, alice.ID)
	if err != nil || len(alicePending) != 0 {
		t.Errorf("expected 0 incoming pending requests for Alice, got %d (err %v)", len(alicePending), err)
	}

	// 3. Bob accepts Alice's request
	accepted, err := repo.AcceptRequest(ctx, reqAB.ID)
	if err != nil {
		t.Fatalf("AcceptRequest failed: %v", err)
	}
	if accepted.Status != friendrequest.StatusAccepted {
		t.Errorf("expected status accepted, got %s", accepted.Status)
	}

	// Accepting an already-accepted request fails with ErrRequestNotPending
	if _, err := repo.AcceptRequest(ctx, reqAB.ID); !errors.Is(err, ErrRequestNotPending) {
		t.Errorf("expected ErrRequestNotPending on second accept, got %v", err)
	}

	// Creating a new request when already friends fails with ErrAlreadyFriends
	if _, err := repo.CreateRequest(ctx, alice.ID, bob.ID, "direct"); !errors.Is(err, ErrAlreadyFriends) {
		t.Errorf("expected ErrAlreadyFriends, got %v", err)
	}

	// 4. Both Alice and Bob see each other in ListFriends
	aliceFriends, err := repo.ListFriends(ctx, alice.ID)
	if err != nil || len(aliceFriends) != 1 || aliceFriends[0].ID != bob.ID {
		t.Errorf("expected Alice's friend to be Bob, got %+v (err %v)", aliceFriends, err)
	}

	bobFriends, err := repo.ListFriends(ctx, bob.ID)
	if err != nil || len(bobFriends) != 1 || bobFriends[0].ID != alice.ID {
		t.Errorf("expected Bob's friend to be Alice, got %+v (err %v)", bobFriends, err)
	}
}