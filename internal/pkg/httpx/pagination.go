package httpx

import (
	"fmt"
	"net/http"
	"strconv"

	"chat-v2/internal/domain"
)

// Pagination holds pagination parameters for list endpoints.
type Pagination struct {
	Cursor *domain.MessageCursor
	Limit  int
}

const (
	minLimit = 1
	maxLimit = 100
	defLimit = 50
)

// ParsePagination extracts and validates pagination parameters from a request.
// 
// Query parameters:
//   - limit: int in range [1, 100], defaults to 50
//   - cursor: base64-encoded MessageCursor for keyset pagination
//
// Returns an error if:
//   - limit is invalid (non-numeric, out of range, or zero)
//   - cursor is provided but cannot be decoded
func ParsePagination(r *http.Request) (Pagination, error) {
	pag := Pagination{Limit: defLimit}

	// Parse limit
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil {
			return pag, fmt.Errorf("invalid limit: %w", err)
		}

		if parsed < minLimit || parsed > maxLimit {
			return pag, fmt.Errorf("limit must be between %d and %d, got %d", minLimit, maxLimit, parsed)
		}

		pag.Limit = parsed
	}

	// Parse cursor
	if rawCursor := r.URL.Query().Get("cursor"); rawCursor != "" {
		cursor, err := domain.DecodeMessageCursor(rawCursor)
		if err != nil {
			return pag, fmt.Errorf("invalid cursor: %w", err)
		}
		pag.Cursor = cursor
	}

	return pag, nil
}
