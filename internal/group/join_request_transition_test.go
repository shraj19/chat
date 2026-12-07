package group

import (
	"context"
	"errors"
	"sync"
	"testing"

	"chat-v2/internal/domain/ent/groupjoinrequest"
	"chat-v2/internal/domain/ent/groupmember"
)

func TestRequestJoin_ApproveTransition(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	requester := createTestUser(t, client, "req")

	grp, _, err := repo.GetOrCreateGroup(ctx, "Approve Transition", "", owner.ID, "private")
	if err != nil {
		t.Fatalf("GetOrCreateGroup failed: %v", err)
	}

	// Requester requests to join.
	jr, err := repo.RequestJoin(ctx, grp.ID, requester.ID)
	if err != nil {
		t.Fatalf("RequestJoin failed: %v", err)
	}
	if jr.Status != groupjoinrequest.StatusPending {
		t.Fatalf("initial status = %q, want pending", jr.Status)
	}

	// Owner approves.
	member, err := repo.ApproveJoinRequest(ctx, grp.ID, jr.ID, owner.ID)
	if err != nil {
		t.Fatalf("ApproveJoinRequest failed: %v", err)
	}
	if member.UserID != requester.ID || member.Role != groupmember.RoleMember {
		t.Errorf("member = %+v, want userID=%s role=member", member, requester.ID)
	}

	// Requester is now a member.
	isMember, err := repo.IsMember(ctx, grp.ID, requester.ID)
	if err != nil || !isMember {
		t.Errorf("IsMember after approve = %v (err=%v), want true", isMember, err)
	}

	// Request status is accepted.
	updated, err := client.GroupJoinRequest.Get(ctx, jr.ID)
	if err != nil {
		t.Fatalf("Get join request failed: %v", err)
	}
	if updated.Status != groupjoinrequest.StatusAccepted {
		t.Errorf("status after approve = %q, want accepted", updated.Status)
	}
	if updated.HandledBy == nil || *updated.HandledBy != owner.ID {
		t.Errorf("handled_by = %v, want %s", updated.HandledBy, owner.ID)
	}
}

func TestRequestJoin_RejectTransition(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	requester := createTestUser(t, client, "req")

	grp, _, err := repo.GetOrCreateGroup(ctx, "Reject Transition", "", owner.ID, "private")
	if err != nil {
		t.Fatalf("GetOrCreateGroup failed: %v", err)
	}

	jr, err := repo.RequestJoin(ctx, grp.ID, requester.ID)
	if err != nil {
		t.Fatalf("RequestJoin failed: %v", err)
	}

	// Owner rejects.
	rejected, err := repo.RejectJoinRequest(ctx, grp.ID, jr.ID, owner.ID)
	if err != nil {
		t.Fatalf("RejectJoinRequest failed: %v", err)
	}
	if rejected.Status != groupjoinrequest.StatusRejected {
		t.Errorf("status after reject = %q, want rejected", rejected.Status)
	}

	// Requester is NOT a member.
	isMember, err := repo.IsMember(ctx, grp.ID, requester.ID)
	if err != nil {
		t.Fatalf("IsMember failed: %v", err)
	}
	if isMember {
		t.Error("IsMember after reject = true, want false")
	}
}

func TestRequestJoin_DuplicatePendingReturnsExisting(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	requester := createTestUser(t, client, "req")

	grp, _, err := repo.GetOrCreateGroup(ctx, "Dup Pending", "", owner.ID, "private")
	if err != nil {
		t.Fatalf("GetOrCreateGroup failed: %v", err)
	}

	jr1, err := repo.RequestJoin(ctx, grp.ID, requester.ID)
	if err != nil {
		t.Fatalf("first RequestJoin failed: %v", err)
	}

	jr2, err := repo.RequestJoin(ctx, grp.ID, requester.ID)
	if err != nil {
		t.Fatalf("second RequestJoin failed: %v", err)
	}
	if jr2.ID != jr1.ID {
		t.Errorf("duplicate request ID = %s, want same as first %s", jr2.ID, jr1.ID)
	}
}

func TestRequestJoin_AlreadyMemberRejected(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	member := createTestUser(t, client, "member")

	grp, _, err := repo.GetOrCreateGroup(ctx, "Already Member", "", owner.ID, "private")
	if err != nil {
		t.Fatalf("GetOrCreateGroup failed: %v", err)
	}
	if _, err := repo.AddMember(ctx, grp.ID, member.ID, "member"); err != nil {
		t.Fatalf("AddMember failed: %v", err)
	}

	if _, err := repo.RequestJoin(ctx, grp.ID, member.ID); !errors.Is(err, ErrAlreadyMember) {
		t.Errorf("RequestJoin for existing member = %v, want ErrAlreadyMember", err)
	}
}

func TestApproveJoinRequest_NotPendingRejected(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	requester := createTestUser(t, client, "req")

	grp, _, err := repo.GetOrCreateGroup(ctx, "Not Pending", "", owner.ID, "private")
	if err != nil {
		t.Fatalf("GetOrCreateGroup failed: %v", err)
	}

	jr, err := repo.RequestJoin(ctx, grp.ID, requester.ID)
	if err != nil {
		t.Fatalf("RequestJoin failed: %v", err)
	}

	// Reject first.
	if _, err := repo.RejectJoinRequest(ctx, grp.ID, jr.ID, owner.ID); err != nil {
		t.Fatalf("RejectJoinRequest failed: %v", err)
	}

	// Approving a non-pending request must fail.
	if _, err := repo.ApproveJoinRequest(ctx, grp.ID, jr.ID, owner.ID); !errors.Is(err, ErrJoinRequestNotPending) {
		t.Errorf("ApproveJoinRequest on rejected = %v, want ErrJoinRequestNotPending", err)
	}
}

func TestConcurrentApproveJoinRequest_OnlyOneSucceeds(t *testing.T) {
	repo, client := setupRepo(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	requester := createTestUser(t, client, "req")

	grp, _, err := repo.GetOrCreateGroup(ctx, "Concurrent Approve", "", owner.ID, "private")
	if err != nil {
		t.Fatalf("GetOrCreateGroup failed: %v", err)
	}

	jr, err := repo.RequestJoin(ctx, grp.ID, requester.ID)
	if err != nil {
		t.Fatalf("RequestJoin failed: %v", err)
	}

	const n = 10
	results := make(chan error, n)
	var wg sync.WaitGroup

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := repo.ApproveJoinRequest(ctx, grp.ID, jr.ID, owner.ID)
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	successCount := 0
	for err := range results {
		if err == nil {
			successCount++
		} else if !errors.Is(err, ErrJoinRequestNotPending) {
			t.Errorf("unexpected error: %v", err)
		}
	}

	if successCount != 1 {
		t.Errorf("expected exactly 1 successful approve from %d concurrent requests, got %d", n, successCount)
	}

	// Verify requester is a member.
	isMember, err := repo.IsMember(ctx, grp.ID, requester.ID)
	if err != nil || !isMember {
		t.Errorf("IsMember after concurrent approve = %v (err=%v), want true", isMember, err)
	}
}