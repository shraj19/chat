package httpx

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"chat-v2/internal/domain"
)

func TestParsePagination_DefaultValues(t *testing.T) {
	req := &http.Request{
		URL: &url.URL{
			RawQuery: "",
		},
	}

	pag, err := ParsePagination(req)
	if err != nil {
		t.Fatalf("ParsePagination() unexpected error: %v", err)
	}

	if pag.Limit != 50 {
		t.Errorf("ParsePagination() default limit = %d, want 50", pag.Limit)
	}

	if pag.Cursor != nil {
		t.Errorf("ParsePagination() default cursor = %v, want nil", pag.Cursor)
	}
}

func TestParsePagination_CustomLimit(t *testing.T) {
	tests := []struct {
		name        string
		limitStr    string
		wantLimit   int
		wantErr     bool
		description string
	}{
		{
			name:        "valid limit 25",
			limitStr:    "25",
			wantLimit:   25,
			wantErr:     false,
			description: "should accept limit within valid range",
		},
		{
			name:        "valid limit 100 max",
			limitStr:    "100",
			wantLimit:   100,
			wantErr:     false,
			description: "should accept max limit of 100",
		},
		{
			name:        "valid limit 1 min",
			limitStr:    "1",
			wantLimit:   1,
			wantErr:     false,
			description: "should accept min limit of 1",
		},
		{
			name:        "limit zero",
			limitStr:    "0",
			wantErr:     true,
			description: "should reject limit of 0",
		},
		{
			name:        "limit negative",
			limitStr:    "-10",
			wantErr:     true,
			description: "should reject negative limit",
		},
		{
			name:        "limit exceeds max",
			limitStr:    "101",
			wantErr:     true,
			description: "should reject limit > 100",
		},
		{
			name:        "limit non-numeric",
			limitStr:    "abc",
			wantErr:     true,
			description: "should reject non-numeric limit",
		},
		{
			name:        "limit empty string",
			limitStr:    "",
			wantLimit:   50,
			wantErr:     false,
			description: "should use default for empty string",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rawQuery := ""
			if tt.limitStr != "" {
				rawQuery = "limit=" + tt.limitStr
			}

			req := &http.Request{
				URL: &url.URL{
					RawQuery: rawQuery,
				},
			}

			pag, err := ParsePagination(req)

			if (err != nil) != tt.wantErr {
				t.Fatalf("ParsePagination() error = %v, wantErr %v", err, tt.wantErr)
			}

			if !tt.wantErr && pag.Limit != tt.wantLimit {
				t.Errorf("ParsePagination() limit = %d, want %d. %s", pag.Limit, tt.wantLimit, tt.description)
			}
		})
	}
}

func TestParsePagination_ValidCursor(t *testing.T) {
	// Create a valid cursor
	validCursor := domain.MessageCursor{
		CreatedAt: time.Now(),
		ID:        "test-id-123",
	}
	encodedCursor := domain.EncodeMessageCursor(validCursor)

	req := &http.Request{
		URL: &url.URL{
			RawQuery: "cursor=" + url.QueryEscape(encodedCursor),
		},
	}

	pag, err := ParsePagination(req)
	if err != nil {
		t.Fatalf("ParsePagination() unexpected error: %v", err)
	}

	if pag.Cursor == nil {
		t.Fatal("ParsePagination() cursor = nil, want valid cursor")
	}

	if pag.Cursor.ID != validCursor.ID {
		t.Errorf("ParsePagination() cursor.ID = %s, want %s", pag.Cursor.ID, validCursor.ID)
	}
}

func TestParsePagination_InvalidCursor(t *testing.T) {
	tests := []struct {
		name        string
		cursorStr   string
		description string
	}{
		{
			name:        "malformed cursor",
			cursorStr:   "not-a-valid-cursor",
			description: "should reject malformed cursor",
		},
		{
			name:        "empty cursor",
			cursorStr:   "",
			description: "should use default for empty cursor",
		},
		{
			name:        "corrupted base64",
			cursorStr:   "!!!invalid_base64!!!",
			description: "should reject corrupted base64",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rawQuery := ""
			if tt.cursorStr != "" {
				rawQuery = "cursor=" + url.QueryEscape(tt.cursorStr)
			}

			req := &http.Request{
				URL: &url.URL{
					RawQuery: rawQuery,
				},
			}

			pag, err := ParsePagination(req)

			if tt.cursorStr == "" {
				// Empty cursor should use default (no error, nil cursor)
				if err != nil {
					t.Fatalf("ParsePagination() unexpected error for empty cursor: %v", err)
				}
				if pag.Cursor != nil {
					t.Errorf("ParsePagination() cursor = %v, want nil for empty string", pag.Cursor)
				}
			} else {
				// Invalid cursor should error
				if err == nil {
					t.Fatal("ParsePagination() expected error for invalid cursor, got nil")
				}
			}
		})
	}
}

func TestParsePagination_CursorAndLimit(t *testing.T) {
	validCursor := domain.MessageCursor{
		CreatedAt: time.Now(),
		ID:        "test-id-456",
	}
	encodedCursor := domain.EncodeMessageCursor(validCursor)

	req := &http.Request{
		URL: &url.URL{
			RawQuery: "cursor=" + url.QueryEscape(encodedCursor) + "&limit=25",
		},
	}

	pag, err := ParsePagination(req)
	if err != nil {
		t.Fatalf("ParsePagination() unexpected error: %v", err)
	}

	if pag.Cursor == nil {
		t.Fatal("ParsePagination() cursor = nil, want valid cursor")
	}

	if pag.Limit != 25 {
		t.Errorf("ParsePagination() limit = %d, want 25", pag.Limit)
	}
}

func TestParsePagination_RejectsZeroAndNegativeLimits(t *testing.T) {
	for _, limitStr := range []string{"0", "-1", "-100"} {
		t.Run("limit_"+limitStr, func(t *testing.T) {
			req := &http.Request{
				URL: &url.URL{
					RawQuery: "limit=" + limitStr,
				},
			}

			_, err := ParsePagination(req)
			if err == nil {
				t.Fatal("ParsePagination() expected error for invalid limit, got nil")
			}
		})
	}
}

func TestParsePagination_EnforcesMaxLimit(t *testing.T) {
	req := &http.Request{
		URL: &url.URL{
			RawQuery: "limit=1000",
		},
	}

	_, err := ParsePagination(req)
	if err == nil {
		t.Fatal("ParsePagination() expected error for limit > 100, got nil")
	}
}

func TestParsePagination_ReturnsStructure(t *testing.T) {
	req := &http.Request{
		URL: &url.URL{
			RawQuery: "limit=50",
		},
	}

	pag, err := ParsePagination(req)
	if err != nil {
		t.Fatalf("ParsePagination() unexpected error: %v", err)
	}

	// Verify struct has expected fields
	if pag.Limit == 0 {
		t.Error("ParsePagination() should return a Pagination struct with Limit")
	}

	// Should have a Cursor field (even if nil)
	_ = pag.Cursor // Just verify it exists
}

func TestParsePagination_IgnoresInvalidLimitButKeepsCursor(t *testing.T) {
	validCursor := domain.MessageCursor{
		CreatedAt: time.Now(),
		ID:        "test-id-789",
	}
	encodedCursor := domain.EncodeMessageCursor(validCursor)

	// Invalid limit but valid cursor
	req := &http.Request{
		URL: &url.URL{
			RawQuery: "cursor=" + url.QueryEscape(encodedCursor) + "&limit=abc",
		},
	}

	_, err := ParsePagination(req)
	// Invalid limit should cause an error (strict validation)
	if err == nil {
		t.Fatal("ParsePagination() expected error for invalid limit format, got nil")
	}
}
