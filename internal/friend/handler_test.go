package friend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	"chat-v2/internal/domain/ent"
	"chat-v2/internal/storage/redis"
	"chat-v2/internal/testutil"
)

// Mock PresenceTracker for testing
type mockPresenceTracker struct {
	data redis.PresenceInfo
	err  error
}

func (m *mockPresenceTracker) GetBulk(_ context.Context, _ []uuid.UUID) (redis.PresenceInfo, error) {
	return m.data, m.err
}

// Setup helpers
func newTestFriendHandler(t *testing.T) (*Handler, *ent.Client) {
	t.Helper()
	requireDB(t)

	entClient := testutil.NewEntClient(t, GetTestDSN())
	repo := NewRepository(entClient)

	return NewHandler(repo), entClient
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

func TestRequest_Success(t *testing.T) {
	h, client := newTestFriendHandler(t)
	fromUser := createTestUser(t, client, "from")
	toUser := createTestUser(t, client, "to")

	req := newRequest(t, http.MethodPost, "/api/friend/request", SendFriendRequestBody{
		ToUserID: toUser.ID.String(),
		Source:   "direct",
	})
	req = withUserContext(t, req, fromUser.ID)

	rec := httptest.NewRecorder()
	handler := h.Request()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d; body: %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var resp CreateFriendRequestResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp.Request.ID == uuid.Nil {
		t.Fatal("response.Request.ID is nil UUID")
	}
}

func TestRequest_InvalidToUserID(t *testing.T) {
	h, _ := newTestFriendHandler(t)
	fromID := uuid.New()

	tests := []struct {
		name       string
		toID       string
		wantStatus int
	}{
		{"invalid UUID", "not-a-uuid", http.StatusBadRequest},
		{"nil UUID", "00000000-0000-0000-0000-000000000000", http.StatusBadRequest},
		{"empty string", "", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := newRequest(t, http.MethodPost, "/api/friend/request", SendFriendRequestBody{
				ToUserID: tt.toID,
			})
			req = withUserContext(t, req, fromID)

			rec := httptest.NewRecorder()
			h.Request().ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestRequest_MissingAuth(t *testing.T) {
	h, _ := newTestFriendHandler(t)

	req := newRequest(t, http.MethodPost, "/api/friend/request", SendFriendRequestBody{
		ToUserID: uuid.New().String(),
	})
	// Don't add user context

	rec := httptest.NewRecorder()
	h.Request().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestList_Success(t *testing.T) {
	h, client := newTestFriendHandler(t)
	user := createTestUser(t, client, "user")

	req := newRequest(t, http.MethodGet, "/api/friend/list", nil)
	req = withUserContext(t, req, user.ID)

	rec := httptest.NewRecorder()
	h.List().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var resp ListFriendsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp.Friends == nil {
		t.Fatal("response.Friends is nil (should be empty slice)")
	}
}

func TestList_MissingAuth(t *testing.T) {
	h, _ := newTestFriendHandler(t)

	req := newRequest(t, http.MethodGet, "/api/friend/list", nil)
	// Don't add user context

	rec := httptest.NewRecorder()
	h.List().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestPending_Success(t *testing.T) {
	h, client := newTestFriendHandler(t)
	user := createTestUser(t, client, "user")

	req := newRequest(t, http.MethodGet, "/api/friend/pending", nil)
	req = withUserContext(t, req, user.ID)

	rec := httptest.NewRecorder()
	h.Pending().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var resp ListFriendRequestsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp.Requests == nil {
		t.Fatal("response.Requests is nil (should be empty slice)")
	}
}

func TestPending_MissingAuth(t *testing.T) {
	h, _ := newTestFriendHandler(t)

	req := newRequest(t, http.MethodGet, "/api/friend/pending", nil)
	// Don't add user context

	rec := httptest.NewRecorder()
	h.Pending().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestPresence_Success(t *testing.T) {
	h, client := newTestFriendHandler(t)
	user := createTestUser(t, client, "user")

	req := newRequest(t, http.MethodGet, "/api/presence", nil)
	req = withUserContext(t, req, user.ID)

	mockTracker := &mockPresenceTracker{
		data: redis.PresenceInfo{},
	}

	rec := httptest.NewRecorder()
	h.Presence(mockTracker).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
}

func TestPresence_MissingAuth(t *testing.T) {
	h, _ := newTestFriendHandler(t)

	req := newRequest(t, http.MethodGet, "/api/presence", nil)
	// Don't add user context

	mockTracker := &mockPresenceTracker{}

	rec := httptest.NewRecorder()
	h.Presence(mockTracker).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestAccept_Success(t *testing.T) {
	t.Skip("skipped: requires testcontainers for Postgres (Windows Docker limitation)")
}

func TestReject_Success(t *testing.T) {
	t.Skip("skipped: requires testcontainers for Postgres (Windows Docker limitation)")
}

// --- Exhaustive AuthN/AuthZ tests for Accept/Reject ---

func newTestFriendRequest(t *testing.T, h *Handler, client *ent.Client, from, to *ent.User) *ent.FriendRequest {
	t.Helper()
	req, err := h.repo.CreateRequest(context.Background(), from.ID, to.ID, "direct")
	if err != nil {
		t.Fatalf("CreateRequest() error: %v", err)
	}
	return req
}

func TestAccept_AuthZ_Matrix(t *testing.T) {
	h, client := newTestFriendHandler(t)

	fromUser := createTestUser(t, client, "from")
	toUser := createTestUser(t, client, "to")

	type tc struct {
		name     string
		actorID  uuid.UUID
		wantCode int
	}
	cases := []tc{
		{"recipient (to_user) accepts", toUser.ID, http.StatusOK},
	}

	req := newTestFriendRequest(t, h, client, fromUser, toUser)
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			r := newRequest(t, http.MethodPost, fmt.Sprintf("/api/friend/%s/accept", req.ID), nil)
			r.SetPathValue("id", req.ID.String())
			r = withUserContext(t, r, tt.actorID)

			rec := httptest.NewRecorder()
			h.Accept().ServeHTTP(rec, r)

			if rec.Code != tt.wantCode {
				t.Errorf("status = %d, want %d; body: %s", rec.Code, tt.wantCode, rec.Body.String())
			}
		})
	}
}

func TestAccept_SenderAndThirdParty_Forbidden(t *testing.T) {
	h, client := newTestFriendHandler(t)

	fromUser := createTestUser(t, client, "from")
	toUser := createTestUser(t, client, "to")
	thirdParty := createTestUser(t, client, "third")

	// Each subtest creates its own fresh request
	for _, actor := range []struct {
		name     string
		actorID  uuid.UUID
		wantCode int
	}{
		{"sender accepts -> 403", fromUser.ID, http.StatusForbidden},
		{"third party accepts -> 403", thirdParty.ID, http.StatusForbidden},
	} {
		t.Run(actor.name, func(t *testing.T) {
			req := newTestFriendRequest(t, h, client, fromUser, toUser)
			r := newRequest(t, http.MethodPost, fmt.Sprintf("/api/friend/%s/accept", req.ID), nil)
			r.SetPathValue("id", req.ID.String())
			r = withUserContext(t, r, actor.actorID)

			rec := httptest.NewRecorder()
			h.Accept().ServeHTTP(rec, r)

			if rec.Code != actor.wantCode {
				t.Errorf("status = %d, want %d; body: %s", rec.Code, actor.wantCode, rec.Body.String())
			}
		})
	}
}

func TestReject_AuthZ_Matrix(t *testing.T) {
	h, client := newTestFriendHandler(t)

	fromUser := createTestUser(t, client, "from")
	toUser := createTestUser(t, client, "to")

	type tc struct {
		name     string
		actorID  uuid.UUID
		wantCode int
	}
	cases := []tc{
		{"recipient (to_user) rejects", toUser.ID, http.StatusOK},
	}

	req := newTestFriendRequest(t, h, client, fromUser, toUser)
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			r := newRequest(t, http.MethodPost, fmt.Sprintf("/api/friend/%s/reject", req.ID), nil)
			r.SetPathValue("id", req.ID.String())
			r = withUserContext(t, r, tt.actorID)

			rec := httptest.NewRecorder()
			h.Reject().ServeHTTP(rec, r)

			if rec.Code != tt.wantCode {
				t.Errorf("status = %d, want %d; body: %s", rec.Code, tt.wantCode, rec.Body.String())
			}
		})
	}
}

func TestReject_SenderAndThirdParty_Forbidden(t *testing.T) {
	h, client := newTestFriendHandler(t)

	fromUser := createTestUser(t, client, "from")
	toUser := createTestUser(t, client, "to")
	thirdParty := createTestUser(t, client, "third")

	for _, actor := range []struct {
		name     string
		actorID  uuid.UUID
		wantCode int
	}{
		{"sender rejects -> 403", fromUser.ID, http.StatusForbidden},
		{"third party rejects -> 403", thirdParty.ID, http.StatusForbidden},
	} {
		t.Run(actor.name, func(t *testing.T) {
			req := newTestFriendRequest(t, h, client, fromUser, toUser)
			r := newRequest(t, http.MethodPost, fmt.Sprintf("/api/friend/%s/reject", req.ID), nil)
			r.SetPathValue("id", req.ID.String())
			r = withUserContext(t, r, actor.actorID)

			rec := httptest.NewRecorder()
			h.Reject().ServeHTTP(rec, r)

			if rec.Code != actor.wantCode {
				t.Errorf("status = %d, want %d; body: %s", rec.Code, actor.wantCode, rec.Body.String())
			}
		})
	}
}

func TestAccept_NotPending_Returns409(t *testing.T) {
	h, client := newTestFriendHandler(t)

	fromUser := createTestUser(t, client, "from")
	toUser := createTestUser(t, client, "to")

	// Create and accept once -> status becomes "accepted"
	req, err := h.repo.CreateRequest(context.Background(), fromUser.ID, toUser.ID, "direct")
	if err != nil {
		t.Fatalf("CreateRequest() error: %v", err)
	}
	if _, err := h.repo.AcceptRequest(context.Background(), req.ID, toUser.ID); err != nil {
		t.Fatalf("first AcceptRequest() error: %v", err)
	}

	// Second accept -> 409 (not pending)
	r := newRequest(t, http.MethodPost, fmt.Sprintf("/api/friend/%s/accept", req.ID), nil)
	r.SetPathValue("id", req.ID.String())
	r = withUserContext(t, r, toUser.ID)

	rec := httptest.NewRecorder()
	h.Accept().ServeHTTP(rec, r)

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want %d; body: %s", rec.Code, http.StatusConflict, rec.Body.String())
	}
}

func TestReject_NotPending_Returns409(t *testing.T) {
	h, client := newTestFriendHandler(t)

	fromUser := createTestUser(t, client, "from")
	toUser := createTestUser(t, client, "to")

	req, err := h.repo.CreateRequest(context.Background(), fromUser.ID, toUser.ID, "direct")
	if err != nil {
		t.Fatalf("CreateRequest() error: %v", err)
	}
	if _, err := h.repo.RejectRequest(context.Background(), req.ID, toUser.ID); err != nil {
		t.Fatalf("first RejectRequest() error: %v", err)
	}

	r := newRequest(t, http.MethodPost, fmt.Sprintf("/api/friend/%s/reject", req.ID), nil)
	r.SetPathValue("id", req.ID.String())
	r = withUserContext(t, r, toUser.ID)

	rec := httptest.NewRecorder()
	h.Reject().ServeHTTP(rec, r)

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want %d; body: %s", rec.Code, http.StatusConflict, rec.Body.String())
	}
}

func TestAccept_NotFound_Returns404(t *testing.T) {
	h, client := newTestFriendHandler(t)
	user := createTestUser(t, client, "user")

	r := newRequest(t, http.MethodPost, "/api/friend/00000000-0000-0000-0000-000000000001/accept", nil)
	r.SetPathValue("id", "00000000-0000-0000-0000-000000000001")
	r = withUserContext(t, r, user.ID)

	rec := httptest.NewRecorder()
	h.Accept().ServeHTTP(rec, r)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d; body: %s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
}

func TestAccept_MissingAuth_Returns401(t *testing.T) {
	h, _ := newTestFriendHandler(t)

	r := newRequest(t, http.MethodPost, "/api/friend/00000000-0000-0000-0000-000000000001/accept", nil)
	r.SetPathValue("id", "00000000-0000-0000-0000-000000000001")

	rec := httptest.NewRecorder()
	h.Accept().ServeHTTP(rec, r)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestReject_MissingAuth_Returns401(t *testing.T) {
	h, _ := newTestFriendHandler(t)

	r := newRequest(t, http.MethodPost, "/api/friend/00000000-0000-0000-0000-000000000001/reject", nil)
	r.SetPathValue("id", "00000000-0000-0000-0000-000000000001")

	rec := httptest.NewRecorder()
	h.Reject().ServeHTTP(rec, r)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestAccept_InvalidRequestID_Returns400(t *testing.T) {
	h, client := newTestFriendHandler(t)
	user := createTestUser(t, client, "user")

	r := newRequest(t, http.MethodPost, "/api/friend/not-a-uuid/accept", nil)
	r.SetPathValue("id", "not-a-uuid")
	r = withUserContext(t, r, user.ID)

	rec := httptest.NewRecorder()
	h.Accept().ServeHTTP(rec, r)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestReject_InvalidRequestID_Returns400(t *testing.T) {
	h, client := newTestFriendHandler(t)
	user := createTestUser(t, client, "user")

	r := newRequest(t, http.MethodPost, "/api/friend/not-a-uuid/reject", nil)
	r.SetPathValue("id", "not-a-uuid")
	r = withUserContext(t, r, user.ID)

	rec := httptest.NewRecorder()
	h.Reject().ServeHTTP(rec, r)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestConcurrentAccept_OnlyOneSucceeds(t *testing.T) {
	h, client := newTestFriendHandler(t)

	fromUser := createTestUser(t, client, "from")
	toUser := createTestUser(t, client, "to")

	req, err := h.repo.CreateRequest(context.Background(), fromUser.ID, toUser.ID, "direct")
	if err != nil {
		t.Fatalf("CreateRequest() error: %v", err)
	}

	const n = 10
	results := make(chan int, n)
	var wg sync.WaitGroup

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := newRequest(t, http.MethodPost, fmt.Sprintf("/api/friend/%s/accept", req.ID), nil)
			r.SetPathValue("id", req.ID.String())
			r = withUserContext(t, r, toUser.ID)

			rec := httptest.NewRecorder()
			h.Accept().ServeHTTP(rec, r)
			results <- rec.Code
		}()
	}
	wg.Wait()
	close(results)

	successCount := 0
	for code := range results {
		if code == http.StatusOK {
			successCount++
		}
	}
	if successCount != 1 {
		t.Errorf("expected exactly 1 successful accept from %d concurrent requests, got %d", n, successCount)
	}
}
