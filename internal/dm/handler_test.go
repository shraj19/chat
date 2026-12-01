package dm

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
	"chat-v2/internal/message"
	"chat-v2/internal/testutil"
)

// Setup helpers
func newTestHandler(t *testing.T) (*Handler, *ent.Client) {
	t.Helper()
	requireDB(t)
	requireMongo(t)

	entClient := testutil.NewEntClient(t, GetTestDSN())
	repo := NewRepository(entClient)

	mongoClient := testutil.NewMongoClient(t, GetTestMongoURI(), GetTestMongoDB())
	msgRepo := message.NewMongoRepository(mongoClient)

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
	h, client := newTestHandler(t)
	user1 := createTestUser(t, client, "user1")
	user2 := createTestUser(t, client, "user2")

	// Create request
	req := newRequest(t, http.MethodPost, "/api/dm/create", CreateDMRequest{
		TargetUserID: user2.ID.String(),
	})
	req = withUserContext(t, req, user1.ID)

	rec := httptest.NewRecorder()
	handler := h.Create()
	handler.ServeHTTP(rec, req)

	// StatusOK or StatusCreated is acceptable
	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want 200 or 201; body: %s", rec.Code, rec.Body.String())
	}

	var resp CreateDMResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp.DM.ID == uuid.Nil {
		t.Fatal("response.DM.ID is nil UUID")
	}
}

func TestCreate_InvalidTargetUserID(t *testing.T) {
	h, _ := newTestHandler(t)
	userID := uuid.New()

	tests := []struct {
		name       string
		targetID   string
		wantStatus int
	}{
		{"invalid UUID", "not-a-uuid", http.StatusBadRequest},
		{"nil UUID", "00000000-0000-0000-0000-000000000000", http.StatusBadRequest},
		{"empty string", "", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := newRequest(t, http.MethodPost, "/api/dm/create", CreateDMRequest{
				TargetUserID: tt.targetID,
			})
			req = withUserContext(t, req, userID)

			rec := httptest.NewRecorder()
			h.Create().ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestCreate_MissingAuth(t *testing.T) {
	h, _ := newTestHandler(t)

	req := newRequest(t, http.MethodPost, "/api/dm/create", CreateDMRequest{
		TargetUserID: uuid.New().String(),
	})
	// Don't add user context

	rec := httptest.NewRecorder()
	h.Create().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestList_Success(t *testing.T) {
	h, _ := newTestHandler(t)
	userID := uuid.New()

	req := newRequest(t, http.MethodGet, "/api/dm/list", nil)
	req = withUserContext(t, req, userID)

	rec := httptest.NewRecorder()
	h.List().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var resp ListDMResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if resp.DMs == nil {
		t.Fatal("response.DMs is nil (should be empty slice, not nil)")
	}
}

func TestList_MissingAuth(t *testing.T) {
	h, _ := newTestHandler(t)

	req := newRequest(t, http.MethodGet, "/api/dm/list", nil)
	// Don't add user context

	rec := httptest.NewRecorder()
	h.List().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestMessages_MissingAuth(t *testing.T) {
	h, _ := newTestHandler(t)

	req := newRequest(t, http.MethodGet, "/api/dm/abc123/messages", nil)
	// Don't add user context

	rec := httptest.NewRecorder()
	h.Messages().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestMessages_InvalidDMID(t *testing.T) {
	h, _ := newTestHandler(t)
	userID := uuid.New()

	req := httptest.NewRequest(http.MethodGet, "/api/dm/not-a-uuid/messages", nil)
	req = withUserContext(t, req, userID)

	rec := httptest.NewRecorder()
	h.Messages().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
