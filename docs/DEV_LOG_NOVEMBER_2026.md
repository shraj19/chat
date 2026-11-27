# Relay — Development Log (November 2026)

> Living log tracking architectural decisions, backend hardening, test verification, and the frontend rebuild.

---

## 2026-11-27 — Audit, Strategy Reset & Message Identity Decision

### Strategy Pivot
Instead of wiring the frontend to the legacy Postgres `Conversation` / `ConversationParticipant` / `Message` schemas (Path A), development is ordered as:
1. **Backend-first tightening:** Wire **MongoDB** for messages + implement the new Ent schemas (`DirectConversation`, `Group`, `GroupMember`, `GroupJoinRequest`, `FriendRequest`, updated `User`) + refresh tokens + full unit, integration, concurrency (`-race`), and security tests.
2. **Frontend rebuild (1–2 days later):** Build a clean UI using `shadcn/ui` (already initialized in `web/components.json`) and reusable components against the finalized backend API.

### Baseline Audit (`go test ./...`)
- `internal/auth`: Passing (`JWTMaker`, password hashing, context helpers, middleware).
- `internal/message`: Unit tests passing (`Service` input validation, `Cursor` encode/decode, error types).
- `internal/conversation`: `miniredis` cache metric tests (`TestParticipantCache_MetricsHit`, `TestParticipantCache_MetricsMiss`) passing; all Ent/Postgres repository tests skipped on this host because rootless Docker is unavailable for Testcontainers.
- `internal/user`: All Ent/Postgres repository tests skipped for the same reason.
- **Zero tests currently exist for:** HTTP handlers (`user`, `conversation`, `message`), `internal/realtime` (Hub / WS handler / Publisher), `internal/middleware`, `internal/storage/*`, and `internal/message/repository_mongo.go`.

### Architectural Decisions Locked In

#### 1. Message Author Identity — Option B (Normalized Across Postgres & MongoDB)
- **Decision:** Keep **only `sender_id`** (`uuid.UUID`) in `MongoMessage` (`internal/message/model.go`) and `domain.Message` (`internal/domain/interfaces.go`).
- **Read path (history):** Batch-hydrate `sender_username` (or conversation alias for unconverted `random` mode chats) in the service/handler layer from Postgres (`WHERE id IN (...)`) or conversation participants.
- **Write/Realtime path (WebSocket):** Always resolve `SenderUsername` (or temp alias) **server-side** from the authenticated `userID` and conversation record—never trust client-supplied `username` in WS query params or JSON frames (`internal/realtime/handler.go`).
- **Rationale:** Avoids stale denormalized usernames across Postgres/MongoDB and prevents leaking real usernames inside `random` match chats (`user1_alias` / `user2_alias` while `converted_to_dm = false`).

---

#### 2. Collaboration & Transport Decisions Confirmed (2026-11-27)
- **WS conversation discriminator:** WebSocket payloads will carry explicit `conversation_type` (`"dm"` | `"group"`) to avoid extra type-lookup queries per frame (`domain.ConversationType`).
- **MongoDB pagination:** Compound `(created_at, _id)` keyset cursor returning newest page reversed to oldest-first (`domain.MessageCursor`, `domain.MessagePage`).
- **Test DB strategy:** Testcontainers by default with optional `TEST_POSTGRES_DSN`, `TEST_MONGO_URI`, `TEST_MONGO_DB`, and `TEST_REDIS_ADDR` overrides in `internal/testutil/containers.go`.
- **Work split:** Repeatable plumbing & test scaffolding handled up front; core Ent repositories, service hydration, WS server-side identity/context hardening, and refresh-token rotation left as learning tasks.

---

### Completed Plumbing & Scaffolding (2026-11-27)

- [x] `docker-compose.local.yml`: Added `mongodb` (`mongo:7`) service, healthcheck, `mongo-data` volume, and `MONGO_URI` / `MONGO_DB_NAME` env vars on `app`.
- [x] `internal/testutil/containers.go`: Added `StartMongo`, `NewMongoClient`, `CleanupMongoData`, `Close()` helpers, env overrides (`TEST_POSTGRES_DSN`, `TEST_MONGO_URI`, `TEST_REDIS_ADDR`), and updated `CleanupEntData` to truncate `FriendRequest`, `GroupJoinRequest`, `GroupMember`, `Group`, and `DirectConversation`.
- [x] `internal/domain/interfaces.go`: Added `ConversationType` (`dm` | `group`), `MessageCursor` (`EncodeMessageCursor` / `DecodeMessageCursor`), `MessagePage`, `SenderUsername` (display-only/hydrated) on `Message`, and updated `MessageRepository` + `MessageEvent`.
- [x] `internal/message/repository_mongo.go` & `cmd/server/main.go`: Added `EnsureIndexes` (compound `(dm_id, created_at, _id)` and `(group_id, created_at, _id)` partial indexes), millisecond timestamp alignment for exact cursor tie-breaking, target XOR validation, clean `(nil, nil)` on `ErrNoDocuments`, and startup `EnsureIndexes` call.
- [x] `internal/message/repository_mongo_test.go` & `internal/message/service_test.go`: Added Mongo validation + cursor encode/decode unit tests, Mongo pagination/tie-break integration tests, and real mocked `Service.Create` / `CachedService.Create` unit tests.

### Verification Run (2026-11-27)
- `go build ./...`: Passed (exit code 0).
- `go test -race -v ./internal/message ./internal/auth ./internal/conversation ./internal/user`:
  - `internal/message`: Unit tests passed (`TestMongoRepository_Create_Validation`, `TestDomainMessageCursor_*`, `TestService_Create_*`, `TestCachedService_Create_WritesThroughToCache`, `TestCursor_*`, `TestOutMessage_Fields`, `TestErrors`); 3 MongoDB integration tests skipped (Docker/Mongo not running on host).
  - `internal/auth`: All unit tests passed.
  - `internal/conversation`: `miniredis` cache metric tests passed; Postgres repository tests skipped (Docker not running on host).
  - `internal/user`: Postgres repository tests skipped (Docker not running on host).

---

### Learning Opportunities (Your Next Core Tasks)

1. **Task L1 — New Ent Repositories (`internal/dm`, `internal/group`, `internal/friend`, `internal/user`)**
   - `user.Repository`: Add `GetByIDs(ctx, []uuid.UUID)` (for batch-hydrating `sender_username`) and `UpdateProfile(ctx, userID, bio, avatarURL, interests, visibility)`.
   - `DirectConversation` repo: `GetOrCreateDM` enforcing `user1_id < user2_id` ordering, `ListByUserID` ordered by `last_message_at`, `IsParticipant`, `GetParticipants`, `UpdateLastMessage`, `ConvertToDM`.
   - `Group` repo: transactional `CreateGroup` (group + owner `GroupMember` + `member_count = 1`), `JoinPublicGroup` / `LeaveGroup`, `GroupJoinRequest` approval flow + owner/admin RBAC.
   - `FriendRequest` repo: `SendRequest` (with mutual-request auto-accept), `Respond`, `ListFriends`.
2. **Task L2 — Service Hydration & Unified Access Control (`internal/message`, `internal/conversation`)**
   - Switch `message.Service`, `MsgCache` (`RedisCache`/`MemoryCache`), and `message.Handler` to `domain.MessageRepository` (Mongo) + `domain.Message` (string IDs).
   - Implement batch hydration (`sender_id -> username` via `user.Repository.GetByIDs`, or `user1_alias`/`user2_alias` for unconverted `random` chats).
   - Unify `message.Handler.List()` response format across cache hit and DB miss.
   - Implement a unified `ParticipantChecker` dispatching by `domain.ConversationType` (`dm` vs `group`).
3. **Task L3 — WebSocket Hardening & Auth Refresh (`internal/realtime`, `internal/auth`)**
   - Extract interfaces in `internal/realtime/handler.go` so WS handler is unit-testable.
   - Resolve `SenderUsername` / alias **server-side** from `userID` (remove client-supplied `username` trust).
   - Thread `conversation_type` (`dm` | `group`), connection/timeout contexts (replace `context.Background()`), and WS error acks.
   - Implement Redis refresh token rotation + family reuse detection (`POST /api/auth/refresh`, `/api/auth/revoke`, `/api/auth/revoke-all`) and 15m access tokens.
