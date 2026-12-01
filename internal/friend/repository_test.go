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
var testMongoURI string
var testMongoDB string
var dbAvailable bool
var mongoAvailable bool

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

	mongo, err := testutil.StartMongo(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: mongodb unavailable, Mongo tests will be skipped: %v\n", err)
	} else {
		mongoAvailable = true
		testMongoURI = mongo.URI
		testMongoDB = mongo.DBName
		defer mongo.Close(ctx)
	}

	code := m.Run()
	os.Exit(code)
}

// Export getters for handler_test.go
func GetTestDSN() string {
	return testDSN
}

func GetTestMongoURI() string {
	return testMongoURI
}

func GetTestMongoDB() string {
	return testMongoDB
}

func requireDB(t *testing.T) {
	t.Helper()
	if !dbAvailable {
		t.Skip("skipping test: postgres unavailable")
	}
}

func requireMongo(t *testing.T) {
	t.Helper()
	if !mongoAvailable {
		t.Skip("skipping test: mongodb unavailable")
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

	// CreateRequest: nil fromUserID
	if _, err := repo.CreateRequest(ctx, uuid.Nil, validID, "direct"); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID for nil fromUserID, got %v", err)
	}
	// CreateRequest: nil toUserID
	if _, err := repo.CreateRequest(ctx, validID, uuid.Nil, "direct"); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID for nil toUserID, got %v", err)
	}
	// CreateRequest: self-request
	if _, err := repo.CreateRequest(ctx, validID, validID, "direct"); !errors.Is(err, ErrSelfFriendRequest) {
		t.Errorf("expected ErrSelfFriendRequest, got %v", err)
	}
	// CreateRequest: invalid source
	if _, err := repo.CreateRequest(ctx, validID, uuid.New(), "search"); !errors.Is(err, ErrInvalidSource) {
		t.Errorf("expected ErrInvalidSource, got %v", err)
	}

	// AcceptRequest: nil requestID → ErrInvalidRequestID (checked before userID)
	if _, err := repo.AcceptRequest(ctx, uuid.Nil, uuid.Nil); !errors.Is(err, ErrInvalidRequestID) {
		t.Errorf("expected ErrInvalidRequestID for nil requestID, got %v", err)
	}
	// AcceptRequest: valid requestID but nil userID → ErrInvalidUserID
	if _, err := repo.AcceptRequest(ctx, validID, uuid.Nil); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID for nil userID in AcceptRequest, got %v", err)
	}

	// RejectRequest: nil requestID → ErrInvalidRequestID
	if _, err := repo.RejectRequest(ctx, uuid.Nil, uuid.Nil); !errors.Is(err, ErrInvalidRequestID) {
		t.Errorf("expected ErrInvalidRequestID for nil requestID in RejectRequest, got %v", err)
	}
	// RejectRequest: valid requestID but nil userID → ErrInvalidUserID
	if _, err := repo.RejectRequest(ctx, validID, uuid.Nil); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID for nil userID in RejectRequest, got %v", err)
	}

	// ListPending: nil userID
	if _, err := repo.ListPending(ctx, uuid.Nil); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
	// ListFriends: nil userID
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
	accepted, err := repo.AcceptRequest(ctx, reqAB.ID, bob.ID)
	if err != nil {
		t.Fatalf("AcceptRequest failed: %v", err)
	}
	if accepted.Status != friendrequest.StatusAccepted {
		t.Errorf("expected status accepted, got %s", accepted.Status)
	}

	// Accepting an already-accepted request fails with ErrRequestNotPending
	if _, err := repo.AcceptRequest(ctx, reqAB.ID, bob.ID); !errors.Is(err, ErrRequestNotPending) {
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

// TestAcceptRequest_Security verifies that only the recipient (ToUserID) can accept.
// The sender and unrelated third parties receive ErrUnauthorized (HTTP 403).
func TestAcceptRequest_Security(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	alice := createTestUser(t, client, "alice")
	bob := createTestUser(t, client, "bob")
	eve := createTestUser(t, client, "eve") // attacker

	req, err := repo.CreateRequest(ctx, alice.ID, bob.ID, "direct")
	if err != nil {
		t.Fatalf("CreateRequest failed: %v", err)
	}

	// Sender (alice) cannot accept her own outgoing request
	if _, err := repo.AcceptRequest(ctx, req.ID, alice.ID); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("sender accepting own request: expected ErrUnauthorized, got %v", err)
	}

	// Unrelated third party (eve) cannot accept
	if _, err := repo.AcceptRequest(ctx, req.ID, eve.ID); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("third-party accepting request: expected ErrUnauthorized, got %v", err)
	}

	// The actual recipient (bob) can accept
	accepted, err := repo.AcceptRequest(ctx, req.ID, bob.ID)
	if err != nil {
		t.Fatalf("legitimate accept failed: %v", err)
	}
	if accepted.Status != friendrequest.StatusAccepted {
		t.Errorf("expected accepted status, got %s", accepted.Status)
	}
}

// TestRejectRequest_HappyPath verifies that the recipient can reject a pending request
// and the status transitions to rejected correctly.
func TestRejectRequest_HappyPath(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	alice := createTestUser(t, client, "alice")
	bob := createTestUser(t, client, "bob")

	req, err := repo.CreateRequest(ctx, alice.ID, bob.ID, "direct")
	if err != nil {
		t.Fatalf("CreateRequest failed: %v", err)
	}

	// Bob rejects Alice's request
	rejected, err := repo.RejectRequest(ctx, req.ID, bob.ID)
	if err != nil {
		t.Fatalf("RejectRequest failed: %v", err)
	}
	if rejected.Status != friendrequest.StatusRejected {
		t.Errorf("expected status rejected, got %s", rejected.Status)
	}

	// A rejected request is no longer pending — cannot reject again
	if _, err := repo.RejectRequest(ctx, req.ID, bob.ID); !errors.Is(err, ErrRequestNotPending) {
		t.Errorf("expected ErrRequestNotPending on second reject, got %v", err)
	}

	// A rejected request cannot be accepted either
	if _, err := repo.AcceptRequest(ctx, req.ID, bob.ID); !errors.Is(err, ErrRequestNotPending) {
		t.Errorf("expected ErrRequestNotPending accepting a rejected request, got %v", err)
	}
}

// TestRejectRequest_Security verifies that only the recipient may reject.
func TestRejectRequest_Security(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	alice := createTestUser(t, client, "alice")
	bob := createTestUser(t, client, "bob")
	eve := createTestUser(t, client, "eve")

	req, err := repo.CreateRequest(ctx, alice.ID, bob.ID, "direct")
	if err != nil {
		t.Fatalf("CreateRequest failed: %v", err)
	}

	// Sender (alice) cannot reject
	if _, err := repo.RejectRequest(ctx, req.ID, alice.ID); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("sender rejecting own request: expected ErrUnauthorized, got %v", err)
	}

	// Third party (eve) cannot reject
	if _, err := repo.RejectRequest(ctx, req.ID, eve.ID); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("third-party rejecting request: expected ErrUnauthorized, got %v", err)
	}

	// Recipient (bob) can reject
	if _, err := repo.RejectRequest(ctx, req.ID, bob.ID); err != nil {
		t.Fatalf("legitimate reject failed: %v", err)
	}
}

// TestAcceptRequest_NotFound verifies that accepting a non-existent ID returns a DB not-found error.
func TestAcceptRequest_NotFound(t *testing.T) {
	repo, _ := setupRepo(t)
	ctx := context.Background()

	_, err := repo.AcceptRequest(ctx, uuid.New(), uuid.New())
	if err == nil {
		t.Error("expected error for non-existent request, got nil")
	}
	if errors.Is(err, ErrInvalidRequestID) || errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected DB not-found, got sentinel: %v", err)
	}
	if !ent.IsNotFound(err) {
		t.Errorf("expected ent.IsNotFound to be true, got: %v", err)
	}
}

// TestRejectRequest_NotFound verifies that rejecting a non-existent ID returns a DB not-found error.
func TestRejectRequest_NotFound(t *testing.T) {
	repo, _ := setupRepo(t)
	ctx := context.Background()

	_, err := repo.RejectRequest(ctx, uuid.New(), uuid.New())
	if err == nil {
		t.Error("expected error for non-existent request, got nil")
	}
	if !ent.IsNotFound(err) {
		t.Errorf("expected ent.IsNotFound to be true, got: %v", err)
	}
}

// TestCreateRequest_AllValidSources checks every valid source value is accepted.
func TestCreateRequest_AllValidSources(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	validSources := []string{"direct", "random", "interest", "group"}

	for _, src := range validSources {
		t.Run("source="+src, func(t *testing.T) {
			sender := createTestUser(t, client, "sender")
			receiver := createTestUser(t, client, "receiver")

			req, err := repo.CreateRequest(ctx, sender.ID, receiver.ID, src)
			if err != nil {
				t.Fatalf("CreateRequest with source %q failed: %v", src, err)
			}
			if req.Source != friendrequest.Source(src) {
				t.Errorf("expected source %q, got %q", src, req.Source)
			}
			if req.Status != friendrequest.StatusPending {
				t.Errorf("expected status pending, got %s", req.Status)
			}
		})
	}
}

// TestCreateRequest_EmptySourceUsesDefault verifies an empty source falls back to the schema default.
func TestCreateRequest_EmptySourceUsesDefault(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	sender := createTestUser(t, client, "sender")
	receiver := createTestUser(t, client, "receiver")

	req, err := repo.CreateRequest(ctx, sender.ID, receiver.ID, "")
	if err != nil {
		t.Fatalf("CreateRequest with empty source failed: %v", err)
	}
	if req.Source != friendrequest.DefaultSource {
		t.Errorf("expected default source %q, got %q", friendrequest.DefaultSource, req.Source)
	}
}

// TestListPending_OnlyIncoming verifies ListPending returns only incoming (ToUserID) requests.
func TestListPending_OnlyIncoming(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	alice := createTestUser(t, client, "alice")
	bob := createTestUser(t, client, "bob")
	charlie := createTestUser(t, client, "charlie")

	if _, err := repo.CreateRequest(ctx, alice.ID, bob.ID, "direct"); err != nil {
		t.Fatalf("CreateRequest failed: %v", err)
	}
	if _, err := repo.CreateRequest(ctx, charlie.ID, alice.ID, "direct"); err != nil {
		t.Fatalf("CreateRequest failed: %v", err)
	}

	alicePending, err := repo.ListPending(ctx, alice.ID)
	if err != nil {
		t.Fatalf("ListPending Alice failed: %v", err)
	}
	// Alice should see only the request from Charlie (incoming), not her own outgoing
	if len(alicePending) != 1 {
		t.Fatalf("expected 1 incoming pending for Alice, got %d", len(alicePending))
	}
	if alicePending[0].FromUserID != charlie.ID {
		t.Errorf("expected pending request from Charlie, got from %s", alicePending[0].FromUserID)
	}

	bobPending, err := repo.ListPending(ctx, bob.ID)
	if err != nil {
		t.Fatalf("ListPending Bob failed: %v", err)
	}
	if len(bobPending) != 1 || bobPending[0].FromUserID != alice.ID {
		t.Errorf("expected 1 pending from Alice for Bob, got %+v", bobPending)
	}
}

// TestListFriends_Empty verifies a user with no friends gets an empty slice, not an error.
func TestListFriends_Empty(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	loner := createTestUser(t, client, "loner")

	friends, err := repo.ListFriends(ctx, loner.ID)
	if err != nil {
		t.Fatalf("ListFriends failed: %v", err)
	}
	if len(friends) != 0 {
		t.Errorf("expected 0 friends, got %d", len(friends))
	}
}
