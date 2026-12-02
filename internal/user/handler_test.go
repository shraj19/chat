package user

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	"chat-v2/internal/domain/ent"
)

// mockUserStore implements UserStore for handler testing.
type mockUserStore struct {
	users   map[uuid.UUID]*ent.User
	byIndex map[string]*ent.User // key: username or email
	err     error
}

func newMockUserStore() *mockUserStore {
	return &mockUserStore{
		users:   make(map[uuid.UUID]*ent.User),
		byIndex: make(map[string]*ent.User),
	}
}

func (m *mockUserStore) Create(ctx context.Context, username, passwordHash, email string) (*ent.User, error) {
	if m.err != nil {
		return nil, m.err
	}
	id := uuid.New()
	u := &ent.User{
		ID:            id,
		Username:      username,
		Email:         email,
		PasswordHash:  passwordHash,
		CreatedAt:     time.Now().UTC(),
	}
	m.users[id] = u
	m.byIndex[username] = u
	m.byIndex[email] = u
	return u, nil
}

func (m *mockUserStore) GetByID(ctx context.Context, id uuid.UUID) (*ent.User, error) {
	if m.err != nil {
		return nil, m.err
	}
	u, ok := m.users[id]
	if !ok {
		return nil, &ent.NotFoundError{}
	}
	return u, nil
}

func (m *mockUserStore) GetByUsername(ctx context.Context, username string) (*ent.User, error) {
	if m.err != nil {
		return nil, m.err
	}
	u, ok := m.byIndex[username]
	if !ok {
		return nil, &ent.NotFoundError{}
	}
	return u, nil
}

func (m *mockUserStore) Search(ctx context.Context, query string, limit int) ([]*ent.User, error) {
	if m.err != nil {
		return nil, m.err
	}
	var results []*ent.User
	for _, u := range m.users {
		if strings.Contains(strings.ToLower(u.Username), strings.ToLower(query)) {
			results = append(results, u)
		}
	}
	if len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

func newTestHandler(t *testing.T) (*Handler, *mockUserStore, *auth.JWTMaker) {
	t.Helper()
	store := newMockUserStore()
	maker, err := auth.NewJWTMaker("test-secret-key-that-is-at-least-32-bytes-long")
	if err != nil {
		t.Fatalf("NewJWTMaker() error: %v", err)
	}
	return NewHandler(store, maker), store, maker
}

func createTestUserInStore(t *testing.T, store *mockUserStore, username, email, password string) *ent.User {
	t.Helper()
	u, err := store.Create(context.Background(), username, password, email)
	if err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	return u
}

func makeAuthRequest(t *testing.T, method, path string, userID uuid.UUID, cookieValue string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if userID != uuid.Nil {
		ctx := auth.SetUserInContext(req.Context(), userID)
		req = req.WithContext(ctx)
	}
	if cookieValue != "" {
		req.AddCookie(&http.Cookie{Name: "access_token", Value: cookieValue})
	}
	return req
}

// --- Me endpoint tests ---

func TestMe_AuthZ(t *testing.T) {
	h, store, maker := newTestHandler(t)

	user1 := createTestUserInStore(t, store, "alice", "alice@example.com", "password123")
	user2 := createTestUserInStore(t, store, "bob", "bob@example.com", "password456")

	// Generate a valid token for user1
	token, err := maker.CreateToken(user1.ID, time.Hour)
	if err != nil {
		t.Fatalf("CreateToken() error: %v", err)
	}

	type tc struct {
		name     string
		userID   uuid.UUID
		cookie   string
		wantCode int
	}
	cases := []tc{
		{"owner (self) -> 200", user1.ID, token, http.StatusOK},
		{"unauthenticated (no cookie, no context) -> 401", uuid.Nil, "", http.StatusUnauthorized},
		{"different authenticated user -> 200 (Me returns own profile)", user2.ID, token, http.StatusOK},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			req := makeAuthRequest(t, http.MethodGet, "/api/auth/me", tt.userID, tt.cookie)
			rec := httptest.NewRecorder()
			h.Me().ServeHTTP(rec, req)

			if rec.Code != tt.wantCode {
				t.Errorf("status = %d, want %d; body: %s", rec.Code, tt.wantCode, rec.Body.String())
			}
		})
	}
}

func TestMe_ReturnsOwnProfile(t *testing.T) {
	h, store, maker := newTestHandler(t)

	user := createTestUserInStore(t, store, "meuser", "me@example.com", "password123")
	token, _ := maker.CreateToken(user.ID, time.Hour)

	req := makeAuthRequest(t, http.MethodGet, "/api/auth/me", user.ID, token)
	rec := httptest.NewRecorder()
	h.Me().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		ID       uuid.UUID `json:"id"`
		Username string    `json:"username"`
		Email    string    `json:"email"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp.ID != user.ID {
		t.Errorf("response ID = %s, want %s", resp.ID, user.ID)
	}
	if resp.Username != user.Username {
		t.Errorf("response username = %q, want %q", resp.Username, user.Username)
	}
	if resp.Email != user.Email {
		t.Errorf("response email = %q, want %q", resp.Email, user.Email)
	}
}

func TestMe_UserNotFound_Returns404(t *testing.T) {
	h, _, maker := newTestHandler(t)

	// Token for a user that doesn't exist in the store
	ghostID := uuid.New()
	token, _ := maker.CreateToken(ghostID, time.Hour)

	req := makeAuthRequest(t, http.MethodGet, "/api/auth/me", ghostID, token)
	rec := httptest.NewRecorder()
	h.Me().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
}

// --- Search endpoint tests ---

func TestSearch_AuthZ(t *testing.T) {
	h, store, maker := newTestHandler(t)

	user1 := createTestUserInStore(t, store, "alice", "alice@example.com", "password123")
	createTestUserInStore(t, store, "bob", "bob@example.com", "password456")
	createTestUserInStore(t, store, "albert", "albert@example.com", "password789")

	token, _ := maker.CreateToken(user1.ID, time.Hour)

	type tc struct {
		name     string
		userID   uuid.UUID
		cookie   string
		wantCode int
	}
	cases := []tc{
		{"authenticated user -> 200", user1.ID, token, http.StatusOK},
		{"unauthenticated -> 401", uuid.Nil, "", http.StatusUnauthorized},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			req := makeAuthRequest(t, http.MethodGet, "/api/auth/search?q=ali", tt.userID, tt.cookie)
			rec := httptest.NewRecorder()
			h.Search().ServeHTTP(rec, req)

			if rec.Code != tt.wantCode {
				t.Errorf("status = %d, want %d; body: %s", rec.Code, tt.wantCode, rec.Body.String())
			}
		})
	}
}

func TestSearch_ReturnsMatchingUsers(t *testing.T) {
	h, store, maker := newTestHandler(t)

	user1 := createTestUserInStore(t, store, "alice", "alice@example.com", "password123")
	createTestUserInStore(t, store, "bob", "bob@example.com", "password456")
	createTestUserInStore(t, store, "albert", "albert@example.com", "password789")

	token, _ := maker.CreateToken(user1.ID, time.Hour)

	req := makeAuthRequest(t, http.MethodGet, "/api/auth/search?q=ali", user1.ID, token)
	rec := httptest.NewRecorder()
	h.Search().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Users []struct {
			ID       uuid.UUID `json:"id"`
			Username string    `json:"username"`
		} `json:"users"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(resp.Users) != 2 {
		t.Errorf("expected 2 matching users, got %d", len(resp.Users))
	}
}

func TestSearch_MissingQuery_Returns400(t *testing.T) {
	h, store, maker := newTestHandler(t)

	user := createTestUserInStore(t, store, "searcher", "searcher@example.com", "password123")
	token, _ := maker.CreateToken(user.ID, time.Hour)

	req := makeAuthRequest(t, http.MethodGet, "/api/auth/search", user.ID, token)
	rec := httptest.NewRecorder()
	h.Search().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

// --- SignUp tests ---

func TestSignUp_InvalidBody_Returns400(t *testing.T) {
	h, _, _ := newTestHandler(t)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/signup", nil)
	rec := httptest.NewRecorder()
	h.SignUp().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
}

// --- Logout tests ---

func TestLogout_Success(t *testing.T) {
	h, _, _ := newTestHandler(t)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	rec := httptest.NewRecorder()
	h.Logout().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

// --- Login tests ---

func TestLogin_WrongPassword_Returns401(t *testing.T) {
	h, store, _ := newTestHandler(t)

	createTestUserInStore(t, store, "loginuser", "login@example.com", "correctpassword")

	// Wrong password
	body := `{"username":"loginuser","password":"wrongpassword"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.Login().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401; body: %s", rec.Code, rec.Body.String())
	}
}

func TestLogin_UserNotFound_Returns401(t *testing.T) {
	h, _, _ := newTestHandler(t)

	body := `{"username":"nonexistent","password":"whatever"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.Login().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401; body: %s", rec.Code, rec.Body.String())
	}
}

func TestLogin_MissingBody_Returns400(t *testing.T) {
	h, _, _ := newTestHandler(t)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	rec := httptest.NewRecorder()
	h.Login().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
}
