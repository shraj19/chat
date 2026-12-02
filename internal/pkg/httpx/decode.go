package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
)

var ErrBodyTooLarge = errors.New("request body too large")

// DecodeJSON reads and decodes a JSON request body into the target value.
// maxBody is the maximum allowed body size in bytes.
//
// It enforces:
// - Maximum body size of maxBody. When the client declares a Content-Length,
//   the body is prechecked before reading; for chunked/unknown-length bodies
//   the limit is enforced while streaming.
// - Disallows unknown JSON fields
// - Rejects trailing JSON values after the first object
//
// Returns ErrBodyTooLarge when the body exceeds maxBody (mappable to HTTP 413),
// or a JSON/syntax error for malformed bodies (mappable to HTTP 400).
func DecodeJSON(r *http.Request, v any, maxBody int64) error {
	if maxBody < 0 {
		return errors.New("invalid max body size")
	}

	// Precheck: Content-Length is -1 for chunked/unknown-length bodies, so a
	// simple greater-than comparison safely covers declared, empty, and unknown
	// lengths without additional branching.
	if r.ContentLength > maxBody {
		return ErrBodyTooLarge
	}

	// Stream-read up to maxBody+1 bytes so an oversized body is detected
	// without buffering more than necessary. Guard against maxBody+1 overflow
	// when maxBody is math.MaxInt64.
	readLimit := maxBody + 1
	if readLimit < 0 {
		readLimit = math.MaxInt64
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, readLimit))
	if err != nil {
		return err
	}
	if int64(len(data)) > maxBody {
		return ErrBodyTooLarge
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(v); err != nil {
		return err
	}

	// Reject multiple JSON values in a single request.
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values in request body")
		}
		return err
	}

	return nil
}
