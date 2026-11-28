package user

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/testutil"
)

var testDSN string

// dbAvailable is false when the Postgres testcontainer could not start (e.g. no
// Docker on the host). DB-backed tests should call requireDB(t) to skip cleanly
// instead of failing; unit tests that don't need Postgres still run.
var dbAvailable bool

func TestMain(m *testing.M) {
	ctx := context.Background()

	pg, err := testutil.StartPostgres(ctx)
	if err != nil {
		// No Docker/Postgres available: run the non-DB tests anyway. DB tests
		// self-skip via requireDB(t).
		fmt.Fprintf(os.Stderr, "warning: postgres unavailable, DB tests will be skipped: %v\n", err)
		os.Exit(m.Run())
	}

	dbAvailable = true
	testDSN = pg.DSN

	code := m.Run()

	_ = pg.Close(ctx)
	os.Exit(code)
}

// requireDB skips the calling test when the Postgres testcontainer is not
// available (no Docker on the host).
func requireDB(t *testing.T) {
	t.Helper()
	if !dbAvailable {
		t.Skip("skipping: Postgres testcontainer not available (Docker required)")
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

func TestCreate_Success(t *testing.T) {
	repo, _ := setupRepo(t)
	ctx := context.Background()

	u, err := repo.Create(ctx, "alice", "hashedpass123", "alice@example.com")
	if err != nil {
		t.Fatalf("Create() error: %v", err)
	}

	if u.Username != "alice" {
		t.Errorf("Username = %q, want %q", u.Username, "alice")
	}
	if u.Email != "alice@example.com" {
		t.Errorf("Email = %q, want %q", u.Email, "alice@example.com")
	}
	if u.ID == uuid.Nil {
		t.Error("ID should not be nil")
	}
	if u.CreatedAt.IsZero() {
		t.Error("CreatedAt should not be zero")
	}
}

func TestCreate_Duplicate(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name    string
		first   [3]string // username, hash, email
		second  [3]string
		wantErr error
	}{
		{
			name:    "duplicate username",
			first:   [3]string{"bob", "hash1", "bob@example.com"},
			second:  [3]string{"bob", "hash2", "bob2@example.com"},
			wantErr: ErrUserExists,
		},
		{
			name:    "duplicate email",
			first:   [3]string{"user1", "hash1", "same@example.com"},
			second:  [3]string{"user2", "hash2", "same@example.com"},
			wantErr: ErrUserExists,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clean slate for each subtest
			localRepo, _ := setupRepo(t)

			_, err := localRepo.Create(ctx, tt.first[0], tt.first[1], tt.first[2])
			if err != nil {
				t.Fatalf("first Create() error: %v", err)
			}

			_, err = localRepo.Create(ctx, tt.second[0], tt.second[1], tt.second[2])
			if err != tt.wantErr {
				t.Errorf("second Create() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestGetByID(t *testing.T) {
	repo, _ := setupRepo(t)
	ctx := context.Background()

	created, _ := repo.Create(ctx, "charlie", "hash", "charlie@example.com")

	tests := []struct {
		name       string
		id         uuid.UUID
		wantErr    bool
		isNotFound bool
	}{
		{"exists", created.ID, false, false},
		{"not found", uuid.New(), true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.GetByID(ctx, tt.id)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				if tt.isNotFound && !ent.IsNotFound(err) {
					t.Errorf("expected NotFound error, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("GetByID() error: %v", err)
			}
			if got.Username != "charlie" {
				t.Errorf("Username = %q, want %q", got.Username, "charlie")
			}
		})
	}
}

func TestGetByUsername(t *testing.T) {
	repo, _ := setupRepo(t)
	ctx := context.Background()

	_, _ = repo.Create(ctx, "diana", "hash", "diana@example.com")

	tests := []struct {
		name       string
		username   string
		wantEmail  string
		wantErr    bool
		isNotFound bool
	}{
		{"exists", "diana", "diana@example.com", false, false},
		{"not found", "nonexistent", "", true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.GetByUsername(ctx, tt.username)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				if tt.isNotFound && !ent.IsNotFound(err) {
					t.Errorf("expected NotFound error, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("GetByUsername() error: %v", err)
			}
			if got.Email != tt.wantEmail {
				t.Errorf("Email = %q, want %q", got.Email, tt.wantEmail)
			}
		})
	}
}

func TestGetByEmail(t *testing.T) {
	repo, _ := setupRepo(t)
	ctx := context.Background()

	_, _ = repo.Create(ctx, "eve", "hash", "eve@example.com")

	tests := []struct {
		name         string
		email        string
		wantUsername string
		wantErr      bool
		isNotFound   bool
	}{
		{"exists", "eve@example.com", "eve", false, false},
		{"not found", "nobody@example.com", "", true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := repo.GetByEmail(ctx, tt.email)

			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				if tt.isNotFound && !ent.IsNotFound(err) {
					t.Errorf("expected NotFound error, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("GetByEmail() error: %v", err)
			}
			if got.Username != tt.wantUsername {
				t.Errorf("Username = %q, want %q", got.Username, tt.wantUsername)
			}
		})
	}
}

func TestSearch(t *testing.T) {
	repo, _ := setupRepo(t)
	ctx := context.Background()

	// Create test users
	_, _ = repo.Create(ctx, "frank", "hash", "frank@example.com")
	_, _ = repo.Create(ctx, "fred", "hash", "fred@example.com")
	_, _ = repo.Create(ctx, "grace", "hash", "grace@example.com")

	tests := []struct {
		name      string
		prefix    string
		limit     int
		wantCount int
		wantFirst string // expected first result username (if any)
	}{
		{"prefix match", "fr", 10, 2, "frank"},
		{"no match", "xyz", 10, 0, ""},
		{"respects limit", "fr", 1, 1, "frank"},
		{"single match", "gra", 10, 1, "grace"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results, err := repo.Search(ctx, tt.prefix, tt.limit)
			if err != nil {
				t.Fatalf("Search() error: %v", err)
			}
			if len(results) != tt.wantCount {
				t.Errorf("result count = %d, want %d", len(results), tt.wantCount)
			}
			if tt.wantFirst != "" && len(results) > 0 && results[0].Username != tt.wantFirst {
				t.Errorf("first result = %q, want %q", results[0].Username, tt.wantFirst)
			}
		})
	}
}

func TestSearch_InvalidLimit_DefaultsTo10(t *testing.T) {
	repo, _ := setupRepo(t)
	ctx := context.Background()

	_, _ = repo.Create(ctx, "user_x", "hash", "x@example.com")

	// Negative limit should default to 10
	results, err := repo.Search(ctx, "user_", -1)
	if err != nil {
		t.Fatalf("Search() error: %v", err)
	}
	if len(results) > 10 {
		t.Errorf("Search() returned %d results, should cap at 10 for invalid limit", len(results))
	}
}

func TestGetByIDs(t *testing.T) {
	repo, _ := setupRepo(t)
	ctx := context.Background()

	u1, err := repo.Create(ctx, "henry", "hash", "henry@example.com")
	if err != nil {
		t.Fatal(err)
	}

	u2, err := repo.Create(ctx, "jane", "hash", "jane@example.com")
	if err != nil {
		t.Fatal(err)
	}

	u3, err := repo.Create(ctx, "john", "hash", "john@example.com")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		ids       []uuid.UUID
		wantCount int
		wantNil   bool
	}{
		{"single user", []uuid.UUID{u1.ID}, 1, false},
		{"multiple users", []uuid.UUID{u1.ID, u2.ID}, 2, false},
		{"non-existent user", []uuid.UUID{uuid.New()}, 0, false},
		{"mixed existing and non-existent", []uuid.UUID{u3.ID, uuid.New()}, 1, false},
		{"empty ids", nil, 0, true},
		{"duplicate ids", []uuid.UUID{u1.ID, u1.ID}, 1, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results, err := repo.GetByIDs(ctx, tt.ids)
			if err != nil {
				t.Fatalf("GetByIDs() error: %v", err)
			}

			if tt.wantNil {
				if results != nil {
					t.Errorf("expected nil, got %v", results)
				}
				return
			}

			if len(results) != tt.wantCount {
				t.Errorf("result count = %d, want %d", len(results), tt.wantCount)
			}
		})
	}
}

func TestUpdateProfile(t *testing.T) {
	repo, _ := setupRepo(t)
	ctx := context.Background()

	u, err := repo.Create(ctx, "alice", "hash", "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		input   UpdateProfileInput
		check   func(t *testing.T, updated *ent.User)
		wantErr error
	}{
		{
			name: "update all fields",
			input: UpdateProfileInput{
				Bio:       ptr("Hello, I'm Alice!"),
				AvatarURL: ptr("http://example.com/avatar.png"),
				Interests: ptr([]string{"reading", "coding"}),
				Visibility: map[string]string{
					"avatar":    "everyone",
					"bio":       "friends",
					"interests": "none",
					"online":    "friends",
				},
			},
			check: func(t *testing.T, updated *ent.User) {
				if updated.Bio == nil || *updated.Bio != "Hello, I'm Alice!" {
					t.Errorf("Bio = %v, want %q", updated.Bio, "Hello, I'm Alice!")
				}

				if updated.AvatarURL == nil || *updated.AvatarURL != "http://example.com/avatar.png" {
					t.Errorf("AvatarURL = %v, want %q", updated.AvatarURL, "http://example.com/avatar.png")
				}

				if !slices.Equal(updated.Interests, []string{"reading", "coding"}) {
					t.Errorf("Interests = %v, want %v", updated.Interests, []string{"reading", "coding"})
				}

				wantVisibility := map[string]string{
					"avatar":    "everyone",
					"bio":       "friends",
					"interests": "none",
					"online":    "friends",
				}

				if diff := compareVisibility(updated.Visibility, wantVisibility); diff != nil {
					t.Errorf("Visibility mismatch: %v", diff)
				}
			},
		},
		{
			name: "partial update bio",
			input: UpdateProfileInput{
				Bio: ptr("Updated bio"),
			},
			check: func(t *testing.T, updated *ent.User) {
				if updated.Bio == nil || *updated.Bio != "Updated bio" {
					t.Errorf("Bio = %v, want %q", updated.Bio, "Updated bio")
				}
			},
		},
		{
			name: "clear bio",
			input: UpdateProfileInput{
				Bio: ptr(""),
			},
			check: func(t *testing.T, updated *ent.User) {
				if updated.Bio != nil {
					t.Errorf("Bio = %v, want nil", updated.Bio)
				}
			},
		},
		{
			name: "clear avatar",
			input: UpdateProfileInput{
				AvatarURL: ptr(""),
			},
			check: func(t *testing.T, updated *ent.User) {
				if updated.AvatarURL != nil {
					t.Errorf("AvatarURL = %v, want nil", updated.AvatarURL)
				}
			},
		},
		{
			name: "clear interests",
			input: UpdateProfileInput{
				Interests: ptr([]string{}),
			},
			check: func(t *testing.T, updated *ent.User) {
				if len(updated.Interests) != 0 {
					t.Errorf("Interests = %v, want empty", updated.Interests)
				}
			},
		},
		{
			name: "partial visibility update preserves other values",
			input: UpdateProfileInput{
				Visibility: map[string]string{
					"bio": "none",
				},
			},
			check: func(t *testing.T, updated *ent.User) {
				// The earlier update set these values.
				want := map[string]string{
					"avatar":    "everyone",
					"bio":       "none",
					"interests": "none",
					"online":    "friends",
				}

				if diff := compareVisibility(updated.Visibility, want); diff != nil {
					t.Errorf("Visibility mismatch: %v", diff)
				}
			},
		},
		{
			name: "invalid visibility key",
			input: UpdateProfileInput{
				Visibility: map[string]string{
					"unknown": "everyone",
				},
			},
			wantErr: ErrInvalidVisibility,
		},
		{
			name: "invalid visibility value",
			input: UpdateProfileInput{
				Visibility: map[string]string{
					"bio": "public",
				},
			},
			wantErr: ErrInvalidVisibility,
		},
		{
			name:    "empty update input",
			input:   UpdateProfileInput{},
			wantErr: ErrEmptyUpdateInput,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated, err := repo.UpdateProfile(ctx, u.ID, tt.input)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("expected error %v, got nil", tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("UpdateProfile() error: %v", err)
			}

			if tt.check != nil {
				tt.check(t, updated)
			}
		})
	}
}

func ptr[T any](v T) *T {
	return &v
}

func compareVisibility(a, b map[string]string) error {
	if len(a) != len(b) {
		return fmt.Errorf("length mismatch: %d vs %d", len(a), len(b))
	}

	for k, v := range a {
		if b[k] != v {
			return fmt.Errorf("value mismatch for key %q: got %q, want %q", k, v, b[k])
		}
	}

	return nil
}
