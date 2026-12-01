package dm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/domain/ent/directconversation"
	"chat-v2/internal/testutil"
)

var testDSN string
var testMongoURI string
var testMongoDB string
var dbAvailable bool
var mongoAvailable bool

// Capitalized TestMain so Go executes it before running tests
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

	if _, _, err := repo.GetOrCreateDM(ctx, uuid.Nil, validID); !errors.Is(err, ErrInvalidParticipants) {
		t.Errorf("expected ErrInvalidParticipants for nil userA, got %v", err)
	}
	if _, _, err := repo.GetOrCreateDM(ctx, validID, validID); !errors.Is(err, ErrInvalidParticipants) {
		t.Errorf("expected ErrInvalidParticipants for identical users, got %v", err)
	}
	if _, err := repo.ListByUserID(ctx, uuid.Nil); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
	if _, err := repo.GetParticipants(ctx, uuid.Nil); !errors.Is(err, ErrInvalidDMID) {
		t.Errorf("expected ErrInvalidDMID, got %v", err)
	}
	if _, err := repo.IsParticipant(ctx, validID, uuid.Nil); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
	if _, err := repo.ConvertToDM(ctx, uuid.Nil); !errors.Is(err, ErrInvalidDMID) {
		t.Errorf("expected ErrInvalidDMID, got %v", err)
	}
}

// --- Integration Tests (Requires Postgres) ---

func TestGetOrCreateDM_NormalizesAndDeduplicates(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	uA := createTestUser(t, client, "alice")
	uB := createTestUser(t, client, "bob")

	// 1. First call creates the DM
	dm1, created, err := repo.GetOrCreateDM(ctx, uA.ID, uB.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !created {
		t.Fatalf("expected created=true on first call")
	}

	// Verify lexical UUID normalization
	expectedU1, expectedU2 := uA.ID, uB.ID
	if expectedU1.String() > expectedU2.String() {
		expectedU1, expectedU2 = expectedU2, expectedU1
	}
	if dm1.User1ID != expectedU1 || dm1.User2ID != expectedU2 {
		t.Errorf("IDs not normalized: got (%s, %s), want (%s, %s)", dm1.User1ID, dm1.User2ID, expectedU1, expectedU2)
	}

	// 2. Second call with reversed arguments returns existing DM without error
	dm2, created2, err := repo.GetOrCreateDM(ctx, uB.ID, uA.ID)
	if err != nil {
		t.Fatalf("unexpected error on duplicate call: %v", err)
	}
	if created2 {
		t.Errorf("expected created=false on duplicate call")
	}
	if dm1.ID != dm2.ID {
		t.Errorf("expected same DM ID %s, got %s", dm1.ID, dm2.ID)
	}
}

func TestListByUserID_OrderingAndEdges(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	me := createTestUser(t, client, "me")
	other1 := createTestUser(t, client, "other1")
	other2 := createTestUser(t, client, "other2")
	stranger := createTestUser(t, client, "stranger")

	dmOld, _, _ := repo.GetOrCreateDM(ctx, me.ID, other1.ID)
	dmNew, _, _ := repo.GetOrCreateDM(ctx, me.ID, other2.ID)
	_, _, _ = repo.GetOrCreateDM(ctx, other1.ID, stranger.ID) // Should not appear

	// Set last_message_at on dmOld to make it sort first
	now := time.Now().UTC()
	_, err := client.DirectConversation.UpdateOneID(dmOld.ID).
		SetLastMessageAt(now).
		Save(ctx)
	if err != nil {
		t.Fatalf("failed to update last_message_at: %v", err)
	}

	list, err := repo.ListByUserID(ctx, me.ID)
	if err != nil {
		t.Fatalf("ListByUserID failed: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 DMs, got %d", len(list))
	}

	// dmOld has non-null LastMessageAt, so it must come before dmNew (OrderNullsLast)
	if list[0].ID != dmOld.ID || list[1].ID != dmNew.ID {
		t.Errorf("unexpected sort order: got [%s, %s], want [%s, %s]", list[0].ID, list[1].ID, dmOld.ID, dmNew.ID)
	}

	// Verify WithUser1() and WithUser2() edges were eager-loaded
	if list[0].Edges.User1 == nil || list[0].Edges.User2 == nil {
		t.Errorf("expected User1 and User2 edges to be loaded")
	}
}

func TestParticipantsAndMembership(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	u1 := createTestUser(t, client, "u1")
	u2 := createTestUser(t, client, "u2")
	outsider := createTestUser(t, client, "outsider")

	dm, _, _ := repo.GetOrCreateDM(ctx, u1.ID, u2.ID)

	participants, err := repo.GetParticipants(ctx, dm.ID)
	if err != nil {
		t.Fatalf("GetParticipants failed: %v", err)
	}
	if len(participants) != 2 {
		t.Fatalf("expected 2 participants, got %d", len(participants))
	}

	isMember, err := repo.IsParticipant(ctx, dm.ID, u1.ID)
	if err != nil || !isMember {
		t.Errorf("expected u1 to be participant (got %v, err %v)", isMember, err)
	}

	isOutsider, err := repo.IsParticipant(ctx, dm.ID, outsider.ID)
	if err != nil || isOutsider {
		t.Errorf("expected outsider not to be participant (got %v, err %v)", isOutsider, err)
	}
}

func TestConvertToDM(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	u1 := createTestUser(t, client, "u1")
	u2 := createTestUser(t, client, "u2")

	// Seed a temporary/ephemeral direct conversation with an expiration timestamp
	u1ID, u2ID := u1.ID, u2.ID
	if u1ID.String() > u2ID.String() {
		u1ID, u2ID = u2ID, u1ID
	}

	ephemeral, err := client.DirectConversation.Create().
		SetChatType(directconversation.ChatTypeRandom).
		SetUser1ID(u1ID).
		SetUser2ID(u2ID).
		SetExpiresAt(time.Now().Add(24 * time.Hour)).
		Save(ctx)
	if err != nil {
		t.Fatalf("failed to seed ephemeral conversation: %v", err)
	}

	converted, err := repo.ConvertToDM(ctx, ephemeral.ID)
	if err != nil {
		t.Fatalf("ConvertToDM failed: %v", err)
	}

	if converted.ChatType != directconversation.ChatTypeDm {
		t.Errorf("expected type %s, got %s", directconversation.ChatTypeDm, converted.ChatType)
	}
	if !converted.ConvertedToDm {
		t.Errorf("expected ConvertedToDm=true")
	}
	if converted.ExpiresAt != nil {
		t.Errorf("expected ExpiresAt to be nil (cleared), got %v", *converted.ExpiresAt)
	}
}
