package user

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chat-v2/internal/auth"
	"chat-v2/internal/testutil"
)

// TestE2E_SignupLoginAuthenticatedRequest exercises the full HTTP flow:
// signup -> login (cookie issued) -> authenticated request using that cookie.
func TestE2E_SignupLoginAuthenticatedRequest(t *testing.T) {
	requireDB(t)
	client := testutil.NewEntClient(t, testDSN)
	t.Cleanup(func() { testutil.CleanupEntData(context.Background(), client) })

	repo := NewRepository(client)
	maker, err := auth.NewJWTMaker("test-secret-key-that-is-at-least-32-bytes-long")
	if err != nil {
		t.Fatalf("NewJWTMaker: %v", err)
	}
	h := NewHandler(repo, maker)
	authMW := auth.Middleware(maker)

	// 1. Sign up.
	signupBody := `{"username":"e2euser","password":"password123","email":"e2e@example.com"}`
	signupReq := httptest.NewRequest(http.MethodPost, "/api/signup", strings.NewReader(signupBody))
	signupReq.Header.Set("Content-Type", "application/json")
	signupRec := httptest.NewRecorder()
	h.SignUp().ServeHTTP(signupRec, signupReq)
	signupResp := signupRec.Result()
	defer signupResp.Body.Close()
	if signupResp.StatusCode != http.StatusCreated {
		t.Fatalf("signup status = %d, want 201; body: %s", signupResp.StatusCode, signupRec.Body.String())
	}

	// 2. Log in -> expect Set-Cookie with access_token.
	loginBody := `{"username":"e2euser","password":"password123"}`
	loginReq := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(loginBody))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	h.Login().ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200; body: %s", loginRec.Code, loginRec.Body.String())
	}

	var cookie *http.Cookie
	loginResp := loginRec.Result()
	defer loginResp.Body.Close()
	for _, c := range loginResp.Cookies() {
		if c.Name == accessTokenCookie {
			cookie = c
			break
		}
	}
	if cookie == nil || cookie.Value == "" {
		t.Fatal("login did not set access_token cookie")
	}

	// 3. Authenticated request using the cookie (no context injection).
	meReq := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	meReq.AddCookie(cookie)
	meRec := httptest.NewRecorder()
	authMW(h.Me()).ServeHTTP(meRec, meReq)
	meResp := meRec.Result()
	defer meResp.Body.Close()
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("me status = %d, want 200; body: %s", meResp.StatusCode, meRec.Body.String())
	}

	var meParsed struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Email    string `json:"email"`
	}
	if err := json.Unmarshal(meRec.Body.Bytes(), &meParsed); err != nil {
		t.Fatalf("unmarshal me response: %v", err)
	}
	if meParsed.Username != "e2euser" || meParsed.Email != "e2e@example.com" {
		t.Errorf("me response = %+v, want username=e2euser email=e2e@example.com", meParsed)
	}

	// 4. Request without cookie -> 401.
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	unauthRec := httptest.NewRecorder()
	authMW(h.Me()).ServeHTTP(unauthRec, unauthReq)
	unauthResp := unauthRec.Result()
	defer unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unauthenticated me status = %d, want 401", unauthResp.StatusCode)
	}
}