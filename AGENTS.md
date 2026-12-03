# Relay Chat — Agent Guide

## Project
Go backend (chat-v2 module) in `chat/`. Uses Postgres (primary), Redis (cache/pubsub), testcontainers for integration tests.

## Build & Test
- Build: `go build ./...`
- Vet: `go vet ./internal/... ./cmd/...`
- Unit tests: `go test ./internal/...`
- Integration tests (require Docker): set env vars first:
  - `$env:DOCKER_HOST="npipe:////./pipe/docker_engine"` (Windows)
  - `$env:TESTCONTAINERS_RYUK_DISABLED="true"`
  - Then: `go test -count=1 -race ./internal/realtime/...` (or specific package)

## Key Conventions
- Auth is access-token only (JWT), short-lived, no refresh/revocation.
- Resource-level authorization enforced per resource in service/handler layers; middleware handles authentication only.
- Validation uses `chat-v2/internal/pkg/validator` with struct tags (`validate:"required"`). Call `validator.Validate(&req)` in handlers after decode.
- Request body limit: `constants.DefaultMaxRequestBody` (1 MB), mapped to HTTP 413.
- Message idempotency: Postgres `(sender_id, client_msg_id)` partial unique index; Redis dedup is NOT wired (dead code in `storage/redis/dedup.go`).
- go-redis v9 handles pub/sub reconnection internally; do not add custom retry loops.
- Message persistence is transactional (message insert + parent metadata update in one tx with rollback).

## Important Paths
- `internal/message/service.go` — Send flow: auth → authorize → validate → idempotency → persist → publish
- `internal/realtime/publisher.go` — Redis pub/sub (relies on go-redis reconnection)
- `internal/pkg/httpx/decode.go` — request body decoding with size limits
- `internal/constants/constant.go` — MaxMessageLength, DefaultMaxRequestBody
- `internal/testutil/containers.go` — testcontainer helpers
- `cmd/server/main.go` — wiring

## Known Limitations
- Friend accept/reject integration tests skipped on Windows (Docker/testcontainers).
- No MongoDB (removed); stale comments in `domain/interfaces.go` reference it.
- No outbox pattern; publish failures are logged only.
- No real-time reconnect catch-up; clients must re-fetch history via REST.
