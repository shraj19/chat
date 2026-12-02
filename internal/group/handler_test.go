package group

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	"chat-v2/internal/domain/ent"
	entgroup "chat-v2/internal/domain/ent/group"
	"chat-v2/internal/domain/ent/groupmember"
	"chat-v2/internal/message"
	"chat-v2/internal/testutil"
)

// Setup helpers
func newTestGroupHandler(t *testing.T) (*Handler, *ent.Client) {
	t.Helper()
	requireDB(t)

	entClient := testutil.NewEntClient(t, GetTestDSN())
	repo := NewRepository(entClient)
	msgRepo := message.NewPostgresRepository(entClient)

	return NewHandler(repo, msgRepo), entClient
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
		t.Fatalf("failed to create test user: %v", err)
	}
	return u
}

func newRequest(t *testing.T, method, path string, body interface{}) *http.Request {
	t.Helper()
	var buf *bytes.Buffer
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("failed to marshal body: %v", err)
		}
		buf = bytes.NewBuffer(jsonBody)
	} else {
		buf = bytes.NewBuffer(nil)
	}

	req := httptest.NewRequest(method, path, buf)
	req.Header.Set("Content-Type", "application/json")
	return req
}

func withUserContext(t *testing.T, r *http.Request, userID uuid.UUID) *http.Request {
	t.Helper()
	ctx := auth.SetUserInContext(r.Context(), userID)
	return r.WithContext(ctx)
}

// --- Tests ---

func TestCreate_Success(t *testing.T) {
	h, client := newTestGroupHandler(t)
	creator := createTestUser(t, client, "creator")

	req := newRequest(t, http.MethodPost, "/api/group/create", CreateGroupRequest{
		Name: "Test Group",
	})
	req = withUserContext(t, req, creator.ID)

	rec := httptest.NewRecorder()
	handler := h.Create()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d; body: %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var resp CreateGroupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp.Group.ID == uuid.Nil {
		t.Fatal("response.Group.ID is nil UUID")
	}
	if resp.Group.Name != "Test Group" {
		t.Errorf("group name = %q, want %q", resp.Group.Name, "Test Group")
	}
}

func TestCreate_InvalidName(t *testing.T) {
	h, client := newTestGroupHandler(t)
	creator := createTestUser(t, client, "creator")

	tests := []struct {
		name       string
		gname      string
		wantStatus int
	}{
		{"empty name", "", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := newRequest(t, http.MethodPost, "/api/group/create", CreateGroupRequest{
				Name: tt.gname,
			})
			req = withUserContext(t, req, creator.ID)

			rec := httptest.NewRecorder()
			h.Create().ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestCreate_MissingAuth(t *testing.T) {
	h, _ := newTestGroupHandler(t)

	req := newRequest(t, http.MethodPost, "/api/group/create", CreateGroupRequest{
		Name: "Test Group",
	})
	// Don't add user context

	rec := httptest.NewRecorder()
	h.Create().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestList_Success(t *testing.T) {
	h, client := newTestGroupHandler(t)
	user := createTestUser(t, client, "user")

	req := newRequest(t, http.MethodGet, "/api/group/list", nil)
	req = withUserContext(t, req, user.ID)

	rec := httptest.NewRecorder()
	h.List().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var resp ListGroupResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp.Groups == nil {
		t.Fatal("response.Groups is nil (should be empty slice)")
	}
}

func TestList_MissingAuth(t *testing.T) {
	h, _ := newTestGroupHandler(t)

	req := newRequest(t, http.MethodGet, "/api/group/list", nil)
	// Don't add user context

	rec := httptest.NewRecorder()
	h.List().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestMembers_MissingAuth(t *testing.T) {
	h, _ := newTestGroupHandler(t)

	req := newRequest(t, http.MethodGet, "/api/group/abc123/members", nil)
	// Don't add user context

	rec := httptest.NewRecorder()
	h.Members().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestMembers_InvalidGroupID(t *testing.T) {
	h, client := newTestGroupHandler(t)
	user := createTestUser(t, client, "user")

	req := httptest.NewRequest(http.MethodGet, "/api/group/not-a-uuid/members", nil)
	req = withUserContext(t, req, user.ID)

	rec := httptest.NewRecorder()
	h.Members().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestLeave_MissingAuth(t *testing.T) {
	h, _ := newTestGroupHandler(t)

	req := newRequest(t, http.MethodPost, "/api/group/abc123/leave", nil)
	// Don't add user context

	rec := httptest.NewRecorder()
	h.Leave().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestLeave_InvalidGroupID(t *testing.T) {
	h, client := newTestGroupHandler(t)
	user := createTestUser(t, client, "user")

	req := newRequest(t, http.MethodPost, "/api/group/not-a-uuid/leave", nil)
	req = withUserContext(t, req, user.ID)

	rec := httptest.NewRecorder()
	h.Leave().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestLeave_OwnerForbidden_MemberAllowed(t *testing.T) {
	h, client := newTestGroupHandler(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	member := createTestUser(t, client, "member")

	grp, _, err := h.repo.GetOrCreateGroup(ctx, "Leave Group", "", owner.ID, entgroup.TypePublic)
	if err != nil {
		t.Fatalf("GetOrCreateGroup failed: %v", err)
	}
	if _, err := h.repo.AddMember(ctx, grp.ID, member.ID, "member"); err != nil {
		t.Fatalf("AddMember failed: %v", err)
	}

	// Owner leave -> 403
	reqOwner := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/leave", grp.ID), nil)
	reqOwner.SetPathValue("id", grp.ID.String())
	reqOwner = withUserContext(t, reqOwner, owner.ID)
	recOwner := httptest.NewRecorder()
	h.Leave().ServeHTTP(recOwner, reqOwner)
	if recOwner.Code != http.StatusForbidden {
		t.Errorf("owner leave status = %d, want 403; body: %s", recOwner.Code, recOwner.Body.String())
	}

	// Member leave -> 200, group persists
	reqMember := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/leave", grp.ID), nil)
	reqMember.SetPathValue("id", grp.ID.String())
	reqMember = withUserContext(t, reqMember, member.ID)
	recMember := httptest.NewRecorder()
	h.Leave().ServeHTTP(recMember, reqMember)
	if recMember.Code != http.StatusOK {
		t.Errorf("member leave status = %d, want 200; body: %s", recMember.Code, recMember.Body.String())
	}
	if _, err := h.repo.GetByID(ctx, grp.ID); err != nil {
		t.Errorf("group should persist after member leaves: %v", err)
	}
}

func TestTransferOwnership_Handler(t *testing.T) {
	h, client := newTestGroupHandler(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	member := createTestUser(t, client, "member")
	grp, _, _ := h.repo.GetOrCreateGroup(ctx, "Transfer Handler Group", "", owner.ID, entgroup.TypePrivate)
	_, _ = h.repo.AddMember(ctx, grp.ID, member.ID, "member")

	// Non-owner -> 403
	reqBad := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/transfer", grp.ID), TransferOwnershipRequest{NewOwnerID: member.ID})
	reqBad.SetPathValue("id", grp.ID.String())
	reqBad = withUserContext(t, reqBad, member.ID)
	recBad := httptest.NewRecorder()
	h.TransferOwnership().ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusForbidden {
		t.Errorf("non-owner transfer status = %d, want 403", recBad.Code)
	}

	// Owner -> 200, roles swapped
	reqOK := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/transfer", grp.ID), TransferOwnershipRequest{NewOwnerID: member.ID})
	reqOK.SetPathValue("id", grp.ID.String())
	reqOK = withUserContext(t, reqOK, owner.ID)
	recOK := httptest.NewRecorder()
	h.TransferOwnership().ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("owner transfer status = %d, want 200; body: %s", recOK.Code, recOK.Body.String())
	}

	roleOld, _ := h.repo.GetRole(ctx, grp.ID, owner.ID)
	roleNew, _ := h.repo.GetRole(ctx, grp.ID, member.ID)
	if roleOld != groupmember.RoleAdmin || roleNew != groupmember.RoleOwner {
		t.Errorf("roles after transfer = (%s, %s), want (admin, owner)", roleOld, roleNew)
	}
}

func TestPromoteAndDemote_Handler(t *testing.T) {
	h, client := newTestGroupHandler(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	admin := createTestUser(t, client, "admin")
	member := createTestUser(t, client, "member")
	grp, _, _ := h.repo.GetOrCreateGroup(ctx, "Promote Handler Group", "", owner.ID, entgroup.TypePrivate)
	_, _ = h.repo.AddMember(ctx, grp.ID, admin.ID, "admin")
	_, _ = h.repo.AddMember(ctx, grp.ID, member.ID, "member")

	// Non-owner promote -> 403
	reqBad := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/members/%s/promote", grp.ID, member.ID), nil)
	reqBad.SetPathValue("id", grp.ID.String())
	reqBad.SetPathValue("userId", member.ID.String())
	reqBad = withUserContext(t, reqBad, admin.ID)
	recBad := httptest.NewRecorder()
	h.PromoteToAdmin().ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusForbidden {
		t.Errorf("non-owner promote status = %d, want 403", recBad.Code)
	}

	// Owner promote -> 200
	reqProm := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/members/%s/promote", grp.ID, member.ID), nil)
	reqProm.SetPathValue("id", grp.ID.String())
	reqProm.SetPathValue("userId", member.ID.String())
	reqProm = withUserContext(t, reqProm, owner.ID)
	recProm := httptest.NewRecorder()
	h.PromoteToAdmin().ServeHTTP(recProm, reqProm)
	if recProm.Code != http.StatusOK {
		t.Fatalf("owner promote status = %d, want 200; body: %s", recProm.Code, recProm.Body.String())
	}

	// Non-owner demote -> 403
	reqDemBad := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/members/%s/demote", grp.ID, member.ID), nil)
	reqDemBad.SetPathValue("id", grp.ID.String())
	reqDemBad.SetPathValue("userId", member.ID.String())
	reqDemBad = withUserContext(t, reqDemBad, admin.ID)
	recDemBad := httptest.NewRecorder()
	h.DemoteToMember().ServeHTTP(recDemBad, reqDemBad)
	if recDemBad.Code != http.StatusForbidden {
		t.Errorf("non-owner demote status = %d, want 403", recDemBad.Code)
	}

	// Owner demote -> 200
	reqDemOK := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/members/%s/demote", grp.ID, member.ID), nil)
	reqDemOK.SetPathValue("id", grp.ID.String())
	reqDemOK.SetPathValue("userId", member.ID.String())
	reqDemOK = withUserContext(t, reqDemOK, owner.ID)
	recDemOK := httptest.NewRecorder()
	h.DemoteToMember().ServeHTTP(recDemOK, reqDemOK)
	if recDemOK.Code != http.StatusOK {
		t.Errorf("owner demote status = %d, want 200; body: %s", recDemOK.Code, recDemOK.Body.String())
	}
}

func TestKickMember_Handler(t *testing.T) {
	h, client := newTestGroupHandler(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	admin1 := createTestUser(t, client, "admin1")
	admin2 := createTestUser(t, client, "admin2")
	member1 := createTestUser(t, client, "member1")
	member2 := createTestUser(t, client, "member2")
	grp, _, _ := h.repo.GetOrCreateGroup(ctx, "Kick Handler Group", "", owner.ID, entgroup.TypePrivate)
	_, _ = h.repo.AddMember(ctx, grp.ID, admin1.ID, "admin")
	_, _ = h.repo.AddMember(ctx, grp.ID, admin2.ID, "admin")
	_, _ = h.repo.AddMember(ctx, grp.ID, member1.ID, "member")
	_, _ = h.repo.AddMember(ctx, grp.ID, member2.ID, "member")

	// Member kick -> 403
	reqMem := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/members/%s/kick", grp.ID, member2.ID), nil)
	reqMem.SetPathValue("id", grp.ID.String())
	reqMem.SetPathValue("userId", member2.ID.String())
	reqMem = withUserContext(t, reqMem, member1.ID)
	recMem := httptest.NewRecorder()
	h.KickMember().ServeHTTP(recMem, reqMem)
	if recMem.Code != http.StatusForbidden {
		t.Errorf("member kick status = %d, want 403", recMem.Code)
	}

	// Admin kick admin -> 403
	reqAdm := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/members/%s/kick", grp.ID, admin2.ID), nil)
	reqAdm.SetPathValue("id", grp.ID.String())
	reqAdm.SetPathValue("userId", admin2.ID.String())
	reqAdm = withUserContext(t, reqAdm, admin1.ID)
	recAdm := httptest.NewRecorder()
	h.KickMember().ServeHTTP(recAdm, reqAdm)
	if recAdm.Code != http.StatusForbidden {
		t.Errorf("admin kick admin status = %d, want 403", recAdm.Code)
	}

	// Admin kick member -> 200
	reqOK := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/members/%s/kick", grp.ID, member1.ID), nil)
	reqOK.SetPathValue("id", grp.ID.String())
	reqOK.SetPathValue("userId", member1.ID.String())
	reqOK = withUserContext(t, reqOK, admin1.ID)
	recOK := httptest.NewRecorder()
	h.KickMember().ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Errorf("admin kick member status = %d, want 200; body: %s", recOK.Code, recOK.Body.String())
	}
}

func TestDeleteGroup_Handler(t *testing.T) {
	h, client := newTestGroupHandler(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	admin := createTestUser(t, client, "admin")
	grp, _, _ := h.repo.GetOrCreateGroup(ctx, "Delete Handler Group", "", owner.ID, entgroup.TypePrivate)
	_, _ = h.repo.AddMember(ctx, grp.ID, admin.ID, "admin")

	// Non-owner -> 403
	reqBad := newRequest(t, http.MethodDelete, fmt.Sprintf("/api/group/%s", grp.ID), nil)
	reqBad.SetPathValue("id", grp.ID.String())
	reqBad = withUserContext(t, reqBad, admin.ID)
	recBad := httptest.NewRecorder()
	h.DeleteGroup().ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusForbidden {
		t.Errorf("non-owner delete status = %d, want 403", recBad.Code)
	}

	// Owner -> 200
	reqOK := newRequest(t, http.MethodDelete, fmt.Sprintf("/api/group/%s", grp.ID), nil)
	reqOK.SetPathValue("id", grp.ID.String())
	reqOK = withUserContext(t, reqOK, owner.ID)
	recOK := httptest.NewRecorder()
	h.DeleteGroup().ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Errorf("owner delete status = %d, want 200; body: %s", recOK.Code, recOK.Body.String())
	}
}

// --- Exhaustive AuthZ tests for group read endpoints ---

func TestGetMessages_NonMember_Returns403(t *testing.T) {
	h, client := newTestGroupHandler(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	member := createTestUser(t, client, "member")
	nonMember := createTestUser(t, client, "nonmember")

	grp, _, _ := h.repo.GetOrCreateGroup(ctx, "Msg Access Group", "", owner.ID, entgroup.TypePrivate)
	_, _ = h.repo.AddMember(ctx, grp.ID, member.ID, "member")

	// Non-member -> 403
	req := newRequest(t, http.MethodGet, fmt.Sprintf("/api/group/%s/messages", grp.ID), nil)
	req.SetPathValue("id", grp.ID.String())
	req = withUserContext(t, req, nonMember.ID)
	rec := httptest.NewRecorder()
	h.GetMessages().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("non-member GetMessages status = %d, want 403", rec.Code)
	}

	// Member -> 200
	reqM := newRequest(t, http.MethodGet, fmt.Sprintf("/api/group/%s/messages", grp.ID), nil)
	reqM.SetPathValue("id", grp.ID.String())
	reqM = withUserContext(t, reqM, member.ID)
	recM := httptest.NewRecorder()
	h.GetMessages().ServeHTTP(recM, reqM)
	if recM.Code != http.StatusOK {
		t.Errorf("member GetMessages status = %d, want 200", recM.Code)
	}

	// Owner -> 200
	reqO := newRequest(t, http.MethodGet, fmt.Sprintf("/api/group/%s/messages", grp.ID), nil)
	reqO.SetPathValue("id", grp.ID.String())
	reqO = withUserContext(t, reqO, owner.ID)
	recO := httptest.NewRecorder()
	h.GetMessages().ServeHTTP(recO, reqO)
	if recO.Code != http.StatusOK {
		t.Errorf("owner GetMessages status = %d, want 200", recO.Code)
	}
}

func TestMembers_NonMember_Returns403(t *testing.T) {
	h, client := newTestGroupHandler(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	member := createTestUser(t, client, "member")
	nonMember := createTestUser(t, client, "nonmember")

	grp, _, _ := h.repo.GetOrCreateGroup(ctx, "Members Access Group", "", owner.ID, entgroup.TypePrivate)
	_, _ = h.repo.AddMember(ctx, grp.ID, member.ID, "member")

	// Non-member -> 403
	req := newRequest(t, http.MethodGet, fmt.Sprintf("/api/group/%s/members", grp.ID), nil)
	req.SetPathValue("id", grp.ID.String())
	req = withUserContext(t, req, nonMember.ID)
	rec := httptest.NewRecorder()
	h.Members().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("non-member Members status = %d, want 403", rec.Code)
	}

	// Member -> 200
	reqM := newRequest(t, http.MethodGet, fmt.Sprintf("/api/group/%s/members", grp.ID), nil)
	reqM.SetPathValue("id", grp.ID.String())
	reqM = withUserContext(t, reqM, member.ID)
	recM := httptest.NewRecorder()
	h.Members().ServeHTTP(recM, reqM)
	if recM.Code != http.StatusOK {
		t.Errorf("member Members status = %d, want 200", recM.Code)
	}
}

// --- Exhaustive AuthZ tests for group join request admin endpoints ---

func TestPendingRequests_NonAdmin_Returns403(t *testing.T) {
	h, client := newTestGroupHandler(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	admin := createTestUser(t, client, "admin")
	member := createTestUser(t, client, "member")
	nonMember := createTestUser(t, client, "nonmember")

	grp, _, _ := h.repo.GetOrCreateGroup(ctx, "JoinReq Group", "", owner.ID, entgroup.TypePrivate)
	_, _ = h.repo.AddMember(ctx, grp.ID, admin.ID, "admin")
	_, _ = h.repo.AddMember(ctx, grp.ID, member.ID, "member")

	// Non-member -> 403
	reqNM := newRequest(t, http.MethodGet, fmt.Sprintf("/api/group/%s/requests", grp.ID), nil)
	reqNM.SetPathValue("id", grp.ID.String())
	reqNM = withUserContext(t, reqNM, nonMember.ID)
	recNM := httptest.NewRecorder()
	h.PendingRequests().ServeHTTP(recNM, reqNM)
	if recNM.Code != http.StatusForbidden {
		t.Errorf("non-member PendingRequests status = %d, want 403", recNM.Code)
	}

	// Member (not admin) -> 403
	reqM := newRequest(t, http.MethodGet, fmt.Sprintf("/api/group/%s/requests", grp.ID), nil)
	reqM.SetPathValue("id", grp.ID.String())
	reqM = withUserContext(t, reqM, member.ID)
	recM := httptest.NewRecorder()
	h.PendingRequests().ServeHTTP(recM, reqM)
	if recM.Code != http.StatusForbidden {
		t.Errorf("member PendingRequests status = %d, want 403", recM.Code)
	}

	// Admin -> 200
	reqA := newRequest(t, http.MethodGet, fmt.Sprintf("/api/group/%s/requests", grp.ID), nil)
	reqA.SetPathValue("id", grp.ID.String())
	reqA = withUserContext(t, reqA, admin.ID)
	recA := httptest.NewRecorder()
	h.PendingRequests().ServeHTTP(recA, reqA)
	if recA.Code != http.StatusOK {
		t.Errorf("admin PendingRequests status = %d, want 200", recA.Code)
	}

	// Owner -> 200
	reqO := newRequest(t, http.MethodGet, fmt.Sprintf("/api/group/%s/requests", grp.ID), nil)
	reqO.SetPathValue("id", grp.ID.String())
	reqO = withUserContext(t, reqO, owner.ID)
	recO := httptest.NewRecorder()
	h.PendingRequests().ServeHTTP(recO, reqO)
	if recO.Code != http.StatusOK {
		t.Errorf("owner PendingRequests status = %d, want 200", recO.Code)
	}
}

func TestApproveRejectRequest_NonAdmin_Returns403(t *testing.T) {
	h, client := newTestGroupHandler(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	admin := createTestUser(t, client, "admin")
	member := createTestUser(t, client, "member")
	requester := createTestUser(t, client, "requester")

	grp, _, _ := h.repo.GetOrCreateGroup(ctx, "ApproveReject Group", "", owner.ID, entgroup.TypePrivate)
	_, _ = h.repo.AddMember(ctx, grp.ID, admin.ID, "admin")
	_, _ = h.repo.AddMember(ctx, grp.ID, member.ID, "member")

	// Create a pending join request
	joinReq, err := h.repo.RequestJoin(ctx, grp.ID, requester.ID)
	if err != nil {
		t.Fatalf("RequestJoin() error: %v", err)
	}

	type tc struct {
		name     string
		actorID  uuid.UUID
		endpoint string // "approve" or "reject"
		wantCode int
	}
	cases := []tc{
		{"non-member approve -> 403", requester.ID, "approve", http.StatusForbidden},
		{"member approve -> 403", member.ID, "approve", http.StatusForbidden},
		{"admin approve -> 200", admin.ID, "approve", http.StatusOK},
		{"owner approve -> 200", owner.ID, "approve", http.StatusOK},
		{"non-member reject -> 403", requester.ID, "reject", http.StatusForbidden},
		{"member reject -> 403", member.ID, "reject", http.StatusForbidden},
		{"admin reject -> 200", admin.ID, "reject", http.StatusOK},
		{"owner reject -> 200", owner.ID, "reject", http.StatusOK},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			// Re-create the join request for each subtest (previous may have changed status)
			_, err := h.repo.RequestJoin(ctx, grp.ID, requester.ID)
			if err != nil && !errors.Is(err, ErrJoinRequestExists) {
				t.Fatalf("RequestJoin() error: %v", err)
			}

			path := fmt.Sprintf("/api/group/%s/requests/%s/%s", grp.ID, joinReq.ID, tt.endpoint)
			req := newRequest(t, http.MethodPost, path, nil)
			req.SetPathValue("id", grp.ID.String())
			req.SetPathValue("requestId", joinReq.ID.String())
			req = withUserContext(t, req, tt.actorID)

			rec := httptest.NewRecorder()
			if tt.endpoint == "approve" {
				h.ApproveRequest().ServeHTTP(rec, req)
			} else {
				h.RejectRequest().ServeHTTP(rec, req)
			}

			if rec.Code != tt.wantCode {
				t.Errorf("status = %d, want %d; body: %s", rec.Code, tt.wantCode, rec.Body.String())
			}
		})
	}
}

func TestJoin_DifferentGroupTypes(t *testing.T) {
	h, client := newTestGroupHandler(t)
	ctx := context.Background()

	owner := createTestUser(t, client, "owner")
	user := createTestUser(t, client, "user")

	// Public group -> direct membership (200)
	pubGrp, _, _ := h.repo.GetOrCreateGroup(ctx, "Public Join Group", "", owner.ID, entgroup.TypePublic)
	reqPub := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/join", pubGrp.ID), nil)
	reqPub.SetPathValue("id", pubGrp.ID.String())
	reqPub = withUserContext(t, reqPub, user.ID)
	recPub := httptest.NewRecorder()
	h.Join().ServeHTTP(recPub, reqPub)
	if recPub.Code != http.StatusOK {
		t.Errorf("public group join status = %d, want 200", recPub.Code)
	}

	// Private group -> pending request (202)
	privGrp, _, _ := h.repo.GetOrCreateGroup(ctx, "Private Join Group", "", owner.ID, entgroup.TypePrivate)
	reqPriv := newRequest(t, http.MethodPost, fmt.Sprintf("/api/group/%s/join", privGrp.ID), nil)
	reqPriv.SetPathValue("id", privGrp.ID.String())
	reqPriv = withUserContext(t, reqPriv, user.ID)
	recPriv := httptest.NewRecorder()
	h.Join().ServeHTTP(recPriv, reqPriv)
	if recPriv.Code != http.StatusAccepted {
		t.Errorf("private group join status = %d, want 202", recPriv.Code)
	}
}
