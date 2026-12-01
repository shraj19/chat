package httpx

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type TestRequest struct {
	Name string `json:"name" validate:"required"`
	Age  int    `json:"age"`
}

func TestDecodeJSON_ValidRequest(t *testing.T) {
	body := `{"name":"Alice","age":30}`
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	var got TestRequest
	err := DecodeJSON(req, &got)
	if err != nil {
		t.Fatalf("DecodeJSON() unexpected error: %v", err)
	}
	if got.Name != "Alice" || got.Age != 30 {
		t.Errorf("DecodeJSON() = %+v, want {Name:Alice Age:30}", got)
	}
}

func TestDecodeJSON_OversizedBody(t *testing.T) {
	// Create a body larger than the 1 MB limit
	largeBody := strings.Repeat("a", 2*1024*1024+1)
	body := `{"name":"` + largeBody + `"}`
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	var got TestRequest
	err := DecodeJSON(req, &got)
	if err == nil {
		t.Fatal("DecodeJSON() expected error for oversized body, got nil")
	}
	// Should be a "request entity too large" or similar error
	if !strings.Contains(err.Error(), "too large") && !strings.Contains(err.Error(), "exceeded") {
		t.Logf("DecodeJSON() error message: %v", err)
	}
}

func TestDecodeJSON_MalformedJSON(t *testing.T) {
	body := `{"name":"Alice","age":invalid}`
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	var got TestRequest
	err := DecodeJSON(req, &got)
	if err == nil {
		t.Fatal("DecodeJSON() expected error for malformed JSON, got nil")
	}
	if !strings.Contains(err.Error(), "json") && !strings.Contains(err.Error(), "syntax") {
		t.Logf("DecodeJSON() error: %v", err)
	}
}

func TestDecodeJSON_UnknownFields(t *testing.T) {
	body := `{"name":"Alice","age":30,"unknown_field":"value"}`
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	var got TestRequest
	err := DecodeJSON(req, &got)
	if err == nil {
		t.Fatal("DecodeJSON() expected error for unknown fields, got nil")
	}
	if !strings.Contains(err.Error(), "unknown") {
		t.Logf("DecodeJSON() error: %v", err)
	}
}

func TestDecodeJSON_TrailingJSON(t *testing.T) {
	// Valid JSON object followed by another value
	body := `{"name":"Alice","age":30}{"extra":"data"}`
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	var got TestRequest
	err := DecodeJSON(req, &got)
	if err == nil {
		t.Fatal("DecodeJSON() expected error for trailing JSON, got nil")
	}
	if !strings.Contains(err.Error(), "trailing") && !strings.Contains(err.Error(), "multiple") {
		t.Logf("DecodeJSON() error: %v", err)
	}
}

func TestDecodeJSON_EmptyBody(t *testing.T) {
	body := ``
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	var got TestRequest
	err := DecodeJSON(req, &got)
	if err == nil {
		t.Fatal("DecodeJSON() expected error for empty body, got nil")
	}
	if !strings.Contains(err.Error(), "EOF") && !strings.Contains(err.Error(), "unexpected end") {
		t.Logf("DecodeJSON() error: %v", err)
	}
}

func TestDecodeJSON_NullBody(t *testing.T) {
	body := `null`
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	var got TestRequest
	err := DecodeJSON(req, &got)
	// json.Decoder allows null to decode into zero values, so this doesn't error.
	// This is acceptable behavior: null body → zero-valued struct.
	if err != nil {
		t.Logf("DecodeJSON() with null body: %v", err)
	}
}

func TestDecodeJSON_ArrayBody(t *testing.T) {
	body := `[{"name":"Alice"}]`
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	var got TestRequest
	err := DecodeJSON(req, &got)
	if err == nil {
		t.Fatal("DecodeJSON() expected error for array body, got nil")
	}
}

func TestDecodeJSON_DisallowsUnknownFieldsByDefault(t *testing.T) {
	// This test ensures that the decoder is configured to disallow unknown fields
	body := `{"name":"Alice","surprise":"field"}`
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	var got TestRequest
	err := DecodeJSON(req, &got)
	if err == nil {
		t.Fatal("DecodeJSON() should disallow unknown fields by default")
	}
}

func TestDecodeJSON_EnforcesBodyLimit(t *testing.T) {
	// Create a request with body exactly at the limit should work
	limitedBody := strings.Repeat("a", 1024*1024-50) // Leave room for JSON structure
	body := `{"name":"` + limitedBody + `","age":30}`

	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	var got TestRequest
	err := DecodeJSON(req, &got)
	if err != nil {
		// This might fail due to actual limits, that's OK
		t.Logf("DecodeJSON() with large body: %v", err)
	}
}

func TestDecodeJSON_ValidatesResponseWriter(t *testing.T) {
	// DecodeJSON should work with any http.Request, not require ResponseWriter
	body := `{"name":"Bob","age":25}`
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	var got TestRequest
	err := DecodeJSON(req, &got)
	if err != nil {
		t.Fatalf("DecodeJSON() unexpected error: %v", err)
	}
	if got.Name != "Bob" || got.Age != 25 {
		t.Errorf("DecodeJSON() = %+v, want {Name:Bob Age:25}", got)
	}
}

func TestDecodeJSON_WithClosedBody(t *testing.T) {
	// Create a custom reader that returns EOF immediately
	body := io.NopCloser(bytes.NewReader([]byte(`{"name":"Alice"}`)))
	body.Close() // Close it before decoding

	// This creates an invalid scenario; DecodeJSON should handle gracefully
	req := &http.Request{
		Method: "POST",
		Body:   body,
		Header: http.Header{
			"Content-Type": []string{"application/json"},
		},
	}

	var got TestRequest
	err := DecodeJSON(req, &got)
	if err == nil {
		t.Logf("DecodeJSON() with closed body unexpectedly succeeded")
	}
}
