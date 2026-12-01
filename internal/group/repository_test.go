package group

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/domain/ent/group"
	"chat-v2/internal/domain/ent/groupmember"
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

	if _, _, err := repo.GetOrCreateGroup(ctx, "   ", "desc", validID, group.TypePublic); !errors.Is(err, ErrInvalidGroupName) {
		t.Errorf("expected ErrInvalidGroupName, got %v", err)
	}
	if _, _, err := repo.GetOrCreateGroup(ctx, "Go Devs", "desc", uuid.Nil, group.TypePublic); !errors.Is(err, ErrInvalidOwnerID) {
		t.Errorf("expected ErrInvalidOwnerID, got %v", err)
	}
	if _, err := repo.AddMember(ctx, uuid.Nil, validID, "member"); !errors.Is(err, ErrInvalidGroupID) {
		t.Errorf("expected ErrInvalidGroupID, got %v", err)
	}
	if _, err := repo.AddMember(ctx, validID, uuid.Nil, "member"); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
	if _, err := repo.AddMember(ctx, validID, validID, "superadmin"); !errors.Is(err, ErrInvalidRole) {
		t.Errorf("expected ErrInvalidRole, got %v", err)
	}
	if _, err := repo.ListByUserID(ctx, uuid.Nil); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
}

// --- Integration Tests (Requires Postgres) ---

func TestGetOrCreateGroup_CreatesOwnerMembershipAndDeduplicates(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")

	// 1. Creates group and adds owner as member
	grp1, created, err := repo.GetOrCreateGroup(ctx, "Backend Team", "Core API discussions", owner.ID, group.TypePrivate)
	if err != nil {
		t.Fatalf("GetOrCreateGroup failed: %v", err)
	}
	if !created {
		t.Fatalf("expected created=true")
	}
	if grp1.Name != "Backend Team" || grp1.OwnerID != owner.ID {
		t.Errorf("unexpected group fields: %+v", grp1)
	}

	isMember, err := repo.IsMember(ctx, grp1.ID, owner.ID)
	if err != nil || !isMember {
		t.Errorf("expected owner to be automatically added as member (got %v, err %v)", isMember, err)
	}

	// 2. Duplicate call for same owner + name returns existing group
	grp2, created2, err := repo.GetOrCreateGroup(ctx, "Backend Team", "Ignored desc", owner.ID, group.TypePrivate)
	if err != nil {
		t.Fatalf("duplicate GetOrCreateGroup failed: %v", err)
	}
	if created2 {
		t.Errorf("expected created=false on duplicate")
	}
	if grp1.ID != grp2.ID {
		t.Errorf("expected same group ID %s, got %s", grp1.ID, grp2.ID)
	}
}

func TestAddMember_And_ListByUserID(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	member := createTestUser(t, client, "member")
	outsider := createTestUser(t, client, "outsider")

	g1, _, _ := repo.GetOrCreateGroup(ctx, "Group One", "", owner.ID, group.TypePrivate)
	g2, _, _ := repo.GetOrCreateGroup(ctx, "Group Two", "", owner.ID, group.TypePublic)
	_, _, _ = repo.GetOrCreateGroup(ctx, "Outsider Group", "", outsider.ID, group.TypePrivate)

	// Default empty role -> "member"
	m1, err := repo.AddMember(ctx, g1.ID, member.ID, "")
	if err != nil {
		t.Fatalf("AddMember failed: %v", err)
	}
	if m1.Role != groupmember.RoleMember {
		t.Errorf("expected default role %s, got %s", groupmember.RoleMember, m1.Role)
	}

	// Duplicate AddMember is idempotent
	m1Dup, err := repo.AddMember(ctx, g1.ID, member.ID, "member")
	if err != nil {
		t.Fatalf("duplicate AddMember failed: %v", err)
	}
	if m1.ID != m1Dup.ID {
		t.Errorf("expected existing member ID %s, got %s", m1.ID, m1Dup.ID)
	}

	// Add member to g2 and bump LastMessageAt on g1 so g1 sorts first
	_, err = repo.AddMember(ctx, g2.ID, member.ID, "member")
	if err != nil {
		t.Fatalf("AddMember g2 failed: %v", err)
	}
	_, err = client.Group.UpdateOneID(g1.ID).
		SetLastMessageAt(time.Now().UTC()).
		Save(ctx)
	if err != nil {
		t.Fatalf("failed to update last_message_at: %v", err)
	}

	groups, err := repo.ListByUserID(ctx, member.ID)
	if err != nil {
		t.Fatalf("ListByUserID failed: %v", err)
	}
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups for member, got %d", len(groups))
	}
	if groups[0].ID != g1.ID || groups[1].ID != g2.ID {
		t.Errorf("unexpected group sort order: got [%s, %s], want [%s, %s]", groups[0].ID, groups[1].ID, g1.ID, g2.ID)
	}
}

func TestListPublicGroups(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")

	pub, _, _ := repo.GetOrCreateGroup(ctx, "Public Lounge", "Open to all", owner.ID, group.TypePublic)
	_, _, _ = repo.GetOrCreateGroup(ctx, "Secret Club", "Invite only", owner.ID, group.TypePrivate)

	publicGroups, err := repo.ListPublicGroups(ctx)
	if err != nil {
		t.Fatalf("ListPublicGroups failed: %v", err)
	}
	if len(publicGroups) != 1 {
		t.Fatalf("expected 1 public group, got %d", len(publicGroups))
	}
	if publicGroups[0].ID != pub.ID {
		t.Errorf("expected group %s, got %s", pub.ID, publicGroups[0].ID)
	}
}
