package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

const maxRequestBody = 1 << 20 // 1 MB

// DecodeJSON reads and decodes a JSON request body into the target value.
// It enforces:
// - Maximum body size of 1 MB
// - Disallows unknown JSON fields
// - Rejects trailing JSON values after the first object
//
// Returns an error if the body is malformed, oversized, contains unknown fields,
// or has trailing JSON.
func DecodeJSON(r *http.Request, v any) error {
	// Enforce a size limit to prevent memory exhaustion.
	limitedReader := io.LimitReader(r.Body, int64(maxRequestBody+1))

	decoder := json.NewDecoder(limitedReader)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(v); err != nil {
		return err
	}

	// Reject multiple JSON values in a single request.
	// If there's trailing content, the next decode will either succeed (which is an error)
	// or return EOF (which is OK).
	var trailingValue any
	if err := decoder.Decode(&trailingValue); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values in request body")
		}
		// Return the actual decode error (might be "request entity too large" or similar)
		return err
	}

	return nil
}
