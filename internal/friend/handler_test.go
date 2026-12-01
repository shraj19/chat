package friend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
