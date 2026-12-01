package group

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
func newTestGroupHandler(t *testing.T) (*Handler, *ent.Client) {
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
		name string
		gname string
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
