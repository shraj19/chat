package constants

const (
	EnvPath = "./.env"

	// DefaultMaxRequestBody is the default maximum size allowed for an HTTP
	// request body (1 MB).
	DefaultMaxRequestBody int64 = 1 << 20

	// MaxMessageLength is the maximum allowed length for a chat message
	// content (in characters).
	MaxMessageLength = 4096
)