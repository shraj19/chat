package auth

import (
	"time"

	"github.com/google/uuid"
)

// TokenMaker creates and verifies authentication tokens.
type TokenMaker interface {
	CreateToken(userID uuid.UUID, duration time.Duration) (string, error)
	VerifyToken(tokenStr string) (*Claims, error)
}
