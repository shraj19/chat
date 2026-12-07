package group

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/domain/ent/group"
	"chat-v2/internal/domain/ent/groupmember"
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
	defer pg.Close(ctx)

	code := m.Run()
	os.Exit(code)
}

// Export getters for handler_test.go
func GetTestDSN() string {
	return testDSN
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
	if _, err := repo.GetRole(ctx, uuid.Nil, validID); !errors.Is(err, ErrInvalidGroupID) {
		t.Errorf("expected ErrInvalidGroupID, got %v", err)
	}
	if _, err := repo.GetRole(ctx, validID, uuid.Nil); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
	if err := repo.LeaveGroup(ctx, uuid.Nil, validID); !errors.Is(err, ErrInvalidGroupID) {
		t.Errorf("expected ErrInvalidGroupID, got %v", err)
	}
	if err := repo.LeaveGroup(ctx, validID, uuid.Nil); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
	if err := repo.TransferOwnership(ctx, uuid.Nil, validID, validID); !errors.Is(err, ErrInvalidGroupID) {
		t.Errorf("expected ErrInvalidGroupID, got %v", err)
	}
	if err := repo.TransferOwnership(ctx, validID, uuid.Nil, validID); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
	if _, err := repo.PromoteToAdmin(ctx, uuid.Nil, validID, validID); !errors.Is(err, ErrInvalidGroupID) {
		t.Errorf("expected ErrInvalidGroupID, got %v", err)
	}
	if _, err := repo.PromoteToAdmin(ctx, validID, uuid.Nil, validID); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
	if _, err := repo.DemoteToMember(ctx, uuid.Nil, validID, validID); !errors.Is(err, ErrInvalidGroupID) {
		t.Errorf("expected ErrInvalidGroupID, got %v", err)
	}
	if _, err := repo.DemoteToMember(ctx, validID, validID, uuid.Nil); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
	if err := repo.KickMember(ctx, uuid.Nil, validID, validID); !errors.Is(err, ErrInvalidGroupID) {
		t.Errorf("expected ErrInvalidGroupID, got %v", err)
	}
	if err := repo.KickMember(ctx, validID, uuid.Nil, validID); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("expected ErrInvalidUserID, got %v", err)
	}
	if err := repo.DeleteGroup(ctx, uuid.Nil, validID); !errors.Is(err, ErrInvalidGroupID) {
		t.Errorf("expected ErrInvalidGroupID, got %v", err)
	}
	if err := repo.DeleteGroup(ctx, validID, uuid.Nil); !errors.Is(err, ErrInvalidOwnerID) {
		t.Errorf("expected ErrInvalidOwnerID, got %v", err)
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

func TestLeaveGroup_OwnerBlocked_MemberAllowed(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	member := createTestUser(t, client, "member")

	grp, _, err := repo.GetOrCreateGroup(ctx, "Lifecycle Group", "", owner.ID, group.TypePublic)
	if err != nil {
		t.Fatalf("GetOrCreateGroup failed: %v", err)
	}
	if grp.MemberCount != 1 {
		t.Errorf("initial member_count = %d, want 1", grp.MemberCount)
	}

	role, err := repo.GetRole(ctx, grp.ID, owner.ID)
	if err != nil || role != groupmember.RoleOwner {
		t.Fatalf("owner role = %q (err=%v), want %q", role, err, groupmember.RoleOwner)
	}

	if _, err := repo.AddMember(ctx, grp.ID, member.ID, "member"); err != nil {
		t.Fatalf("AddMember failed: %v", err)
	}
	grp, _ = repo.GetByID(ctx, grp.ID)
	if grp.MemberCount != 2 {
		t.Errorf("member_count after add = %d, want 2", grp.MemberCount)
	}

	// Owner cannot leave
	if err := repo.LeaveGroup(ctx, grp.ID, owner.ID); !errors.Is(err, ErrOwnerCannotLeave) {
		t.Errorf("owner LeaveGroup error = %v, want ErrOwnerCannotLeave", err)
	}

	// Regular member can leave, group persists, member_count decrements
	if err := repo.LeaveGroup(ctx, grp.ID, member.ID); err != nil {
		t.Fatalf("member LeaveGroup failed: %v", err)
	}
	grp, err = repo.GetByID(ctx, grp.ID)
	if err != nil {
		t.Fatalf("expected group to persist after member left: %v", err)
	}
	if grp.MemberCount != 1 {
		t.Errorf("member_count after leave = %d, want 1", grp.MemberCount)
	}
}

func TestTransferOwnership(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	member := createTestUser(t, client, "member")
	outsider := createTestUser(t, client, "outsider")

	grp, _, _ := repo.GetOrCreateGroup(ctx, "Transfer Group", "", owner.ID, group.TypePrivate)
	_, _ = repo.AddMember(ctx, grp.ID, member.ID, "member")

	// Non-owner cannot transfer
	if err := repo.TransferOwnership(ctx, grp.ID, member.ID, outsider.ID); !errors.Is(err, ErrNotGroupOwner) {
		t.Errorf("non-owner TransferOwnership = %v, want ErrNotGroupOwner", err)
	}

	// Cannot transfer to non-member
	if err := repo.TransferOwnership(ctx, grp.ID, owner.ID, outsider.ID); !errors.Is(err, ErrNotGroupMember) {
		t.Errorf("transfer to outsider = %v, want ErrNotGroupMember", err)
	}

	// Valid transfer swaps roles and updates Group.owner_id
	if err := repo.TransferOwnership(ctx, grp.ID, owner.ID, member.ID); err != nil {
		t.Fatalf("TransferOwnership failed: %v", err)
	}

	updatedGrp, _ := repo.GetByID(ctx, grp.ID)
	if updatedGrp.OwnerID != member.ID {
		t.Errorf("Group.OwnerID = %s, want %s", updatedGrp.OwnerID, member.ID)
	}
	oldOwnerRole, _ := repo.GetRole(ctx, grp.ID, owner.ID)
	newOwnerRole, _ := repo.GetRole(ctx, grp.ID, member.ID)
	if oldOwnerRole != groupmember.RoleAdmin {
		t.Errorf("old owner role = %s, want admin", oldOwnerRole)
	}
	if newOwnerRole != groupmember.RoleOwner {
		t.Errorf("new owner role = %s, want owner", newOwnerRole)
	}

	// Previous owner can now leave
	if err := repo.LeaveGroup(ctx, grp.ID, owner.ID); err != nil {
		t.Errorf("previous owner LeaveGroup failed: %v", err)
	}
}

func TestPromoteAndDemote(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	admin := createTestUser(t, client, "admin")
	member := createTestUser(t, client, "member")

	grp, _, _ := repo.GetOrCreateGroup(ctx, "Role Group", "", owner.ID, group.TypePrivate)
	_, _ = repo.AddMember(ctx, grp.ID, admin.ID, "admin")
	_, _ = repo.AddMember(ctx, grp.ID, member.ID, "member")

	// Admin cannot promote
	if _, err := repo.PromoteToAdmin(ctx, grp.ID, admin.ID, member.ID); !errors.Is(err, ErrCannotPromoteAdmin) {
		t.Errorf("admin PromoteToAdmin = %v, want ErrCannotPromoteAdmin", err)
	}

	// Owner promotes member -> admin
	promoted, err := repo.PromoteToAdmin(ctx, grp.ID, owner.ID, member.ID)
	if err != nil || promoted.Role != groupmember.RoleAdmin {
		t.Fatalf("owner PromoteToAdmin = (%v, %v), want RoleAdmin", promoted, err)
	}

	// Non-owner cannot demote
	if _, err := repo.DemoteToMember(ctx, grp.ID, admin.ID, member.ID); !errors.Is(err, ErrNotGroupOwner) {
		t.Errorf("admin DemoteToMember = %v, want ErrNotGroupOwner", err)
	}

	// Owner cannot demote owner
	if _, err := repo.DemoteToMember(ctx, grp.ID, owner.ID, owner.ID); !errors.Is(err, ErrCannotDemoteOwner) {
		t.Errorf("demote owner = %v, want ErrCannotDemoteOwner", err)
	}

	// Owner demotes admin -> member
	demoted, err := repo.DemoteToMember(ctx, grp.ID, owner.ID, member.ID)
	if err != nil || demoted.Role != groupmember.RoleMember {
		t.Fatalf("owner DemoteToMember = (%v, %v), want RoleMember", demoted, err)
	}
}

func TestKickMember(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	admin1 := createTestUser(t, client, "admin1")
	admin2 := createTestUser(t, client, "admin2")
	member1 := createTestUser(t, client, "member1")
	member2 := createTestUser(t, client, "member2")

	grp, _, _ := repo.GetOrCreateGroup(ctx, "Kick Group", "", owner.ID, group.TypePrivate)
	_, _ = repo.AddMember(ctx, grp.ID, admin1.ID, "admin")
	_, _ = repo.AddMember(ctx, grp.ID, admin2.ID, "admin")
	_, _ = repo.AddMember(ctx, grp.ID, member1.ID, "member")
	_, _ = repo.AddMember(ctx, grp.ID, member2.ID, "member")

	// Regular member cannot kick
	if err := repo.KickMember(ctx, grp.ID, member1.ID, member2.ID); !errors.Is(err, ErrNotGroupAdmin) {
		t.Errorf("member KickMember = %v, want ErrNotGroupAdmin", err)
	}

	// Admin cannot kick owner
	if err := repo.KickMember(ctx, grp.ID, admin1.ID, owner.ID); !errors.Is(err, ErrCannotKickOwner) {
		t.Errorf("admin kick owner = %v, want ErrCannotKickOwner", err)
	}

	// Admin cannot kick another admin
	if err := repo.KickMember(ctx, grp.ID, admin1.ID, admin2.ID); !errors.Is(err, ErrCannotKickAdmin) {
		t.Errorf("admin kick admin = %v, want ErrCannotKickAdmin", err)
	}

	// Admin can kick regular member
	if err := repo.KickMember(ctx, grp.ID, admin1.ID, member1.ID); err != nil {
		t.Fatalf("admin kick member failed: %v", err)
	}

	// Owner can kick admin
	if err := repo.KickMember(ctx, grp.ID, owner.ID, admin2.ID); err != nil {
		t.Fatalf("owner kick admin failed: %v", err)
	}

	updated, _ := repo.GetByID(ctx, grp.ID)
	if updated.MemberCount != 3 {
		t.Errorf("member_count = %d, want 3", updated.MemberCount)
	}
}

func TestDeleteGroup(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	admin := createTestUser(t, client, "admin")
	requester := createTestUser(t, client, "req")

	grp, _, _ := repo.GetOrCreateGroup(ctx, "Delete Group", "", owner.ID, group.TypePrivate)
	_, _ = repo.AddMember(ctx, grp.ID, admin.ID, "admin")
	_, _ = repo.RequestJoin(ctx, grp.ID, requester.ID)

	// Non-owner cannot delete
	if err := repo.DeleteGroup(ctx, grp.ID, admin.ID); !errors.Is(err, ErrNotGroupOwner) {
		t.Errorf("non-owner DeleteGroup = %v, want ErrNotGroupOwner", err)
	}

	// Owner deletes group and cascades members + join requests
	if err := repo.DeleteGroup(ctx, grp.ID, owner.ID); err != nil {
		t.Fatalf("owner DeleteGroup failed: %v", err)
	}

	if _, err := repo.GetByID(ctx, grp.ID); !ent.IsNotFound(err) {
		t.Errorf("expected group to be deleted, got err=%v", err)
	}
	members, _ := repo.GetMembers(ctx, grp.ID)
	if len(members) != 0 {
		t.Errorf("expected 0 remaining members, got %d", len(members))
	}
}

func TestConcurrentGetOrCreateGroup_OnlyOneCreated(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")

	const n = 10
	type result struct {
		groupID uuid.UUID
		created bool
		err     error
	}
	results := make(chan result, n)
	var wg sync.WaitGroup

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			grp, created, err := repo.GetOrCreateGroup(ctx, "Concurrent Group", "desc", owner.ID, group.TypePrivate)
			results <- result{groupID: grp.ID, created: created, err: err}
		}()
	}
	wg.Wait()
	close(results)

	createdCount := 0
	var groupID uuid.UUID
	for r := range results {
		if r.err != nil {
			t.Errorf("GetOrCreateGroup error: %v", r.err)
			continue
		}
		if r.created {
			createdCount++
			groupID = r.groupID
		}
	}

	if createdCount != 1 {
		t.Errorf("expected exactly 1 created group from %d concurrent requests, got %d", n, createdCount)
	}

	// Verify all goroutines got the same group ID.
	for r := range results {
		if r.groupID != groupID {
			t.Errorf("expected same group ID %s, got %s", groupID, r.groupID)
		}
	}

	// Verify owner is a member.
	isMember, err := repo.IsMember(ctx, groupID, owner.ID)
	if err != nil || !isMember {
		t.Errorf("IsMember after concurrent create = %v (err=%v), want true", isMember, err)
	}

	// Verify only one owner membership exists.
	members, err := repo.GetMembers(ctx, groupID)
	if err != nil {
		t.Fatalf("GetMembers failed: %v", err)
	}
	if len(members) != 1 {
		t.Errorf("expected 1 member (owner), got %d", len(members))
	}
}
