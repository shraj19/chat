# Relay — Development Plan

---

## 1. Refresh Token Implementation

### Problem
The access token (JWT) expires after 24 hours with no way to silently renew the session. Users are forced to re-login daily. There's also no way to revoke individual sessions without rotating the JWT secret (which invalidates ALL sessions globally).

### Goal
Implement a refresh token mechanism that enables:
- Short-lived access tokens (15 minutes)
- Long-lived refresh tokens (7 days)
- Silent token renewal without user interaction
- Per-session revocation capability
- Token theft detection via rotation

### Design

**Token Pair:**

| Token | Lifetime | Storage | Purpose |
|-------|----------|---------|---------|
| Access Token | 15 min | `access_token` cookie (HttpOnly, Secure, SameSite=None, Path=/api/) | Authenticates API requests |
| Refresh Token | 7 days | `refresh_token` cookie (HttpOnly, Secure, SameSite=None, Path=/api/auth) | Obtains new access tokens |

**New Endpoints:**
- `POST /api/auth/refresh` — Accepts refresh token cookie, returns new token pair
- `POST /api/auth/revoke` — Invalidates a specific refresh token (logout from device)
- `POST /api/auth/revoke-all` — Invalidates all refresh tokens for user

**Refresh Token Storage (Redis):**
```
Key:    refresh:{token_id}
Value:  JSON { user_id, family_id, created_at, expires_at }
TTL:    7 days

Key:    refresh_family:{family_id}
Value:  "valid" | "revoked"
TTL:    7 days
```

Token families enable reuse detection: if a rotated-out token is reused, the entire family is invalidated.

**Flow:**
```mermaid
sequenceDiagram
    participant C as Client
    participant S as Server
    participant R as Redis

    Note over C,S: Login
    C->>S: POST /api/login (credentials)
    S->>R: Store refresh token (family_id, 7d TTL)
    S->>C: Set access_token (15min) + refresh_token (7d) cookies

    Note over C,S: Normal API call
    C->>S: GET /api/conversations (access_token cookie)
    S->>S: Verify JWT (no Redis/DB hit)
    S->>C: 200 OK

    Note over C,S: Token expired
    C->>S: GET /api/conversations (expired access_token)
    S->>C: 401 Unauthorized
    C->>S: POST /api/auth/refresh (refresh_token cookie)
    S->>R: Validate refresh token + check family status
    S->>R: Delete old refresh token
    S->>R: Store new refresh token (same family_id)
    S->>C: Set new access_token (15min) + new refresh_token (7d)

    Note over C,S: Token theft detected
    C->>S: POST /api/auth/refresh (already-rotated token)
    S->>R: Token not found (was rotated)
    S->>R: Revoke entire token family
    S->>C: 401 (forces re-login on ALL devices in family)
```

### Tasks
- [ ] Add `refresh_token` field to Redis key design
- [ ] Implement token family tracking for reuse detection
- [ ] Create `/api/auth/refresh` handler in `internal/auth/`
- [ ] Create `/api/auth/revoke` and `/api/auth/revoke-all` handlers
- [ ] Update `internal/user/handler.go` Login to issue both tokens
- [ ] Update `internal/user/handler.go` Logout to revoke refresh token
- [ ] Shorten access token to 15 minutes
- [ ] Add refresh token cookie with Path restricted to `/api/auth`
- [ ] Frontend: add axios interceptor to call `/api/auth/refresh` on 401
- [ ] Add reuse detection (revoke family if rotated token is reused)
- [ ] Tests: refresh flow, rotation, reuse detection, expiry, revoke-all
- [ ] Update OVERVIEW.md auth flow diagram

### Security Considerations
- **Rotation**: Every refresh invalidates the old token (prevents replay)
- **Family tracking**: Detects token theft when old token is reused after rotation
- **Path restriction**: `/api/auth` path prevents refresh cookie from being sent on every request
- **Redis storage**: Enables instant revocation (unlike stateless JWTs)
- **Short access token**: Limits damage window if access token is compromised

---

## 2. Decouple Private and Group Conversations at Database Level

### Problem
Private (1:1) and group conversations share the same `conversations` table and `conversation_participants` table. This creates:
- Columns only relevant to one type (`canonical_name` for private, `title` for group)
- Handler-level type checks to prevent join/leave on private conversations
- Impossible to add group-specific features (admin roles, permissions, invite links) without polluting private conversations
- Impossible to add private-specific features (blocking) without affecting groups
- Query overhead: type filtering on every query

### Goal
Separate private and group conversations into distinct Ent schemas/tables, enabling independent feature evolution.

---

### Critical Design Decision: Message FK Strategy

| Option | Approach | Migration Risk | Code Impact | Verdict |
|--------|----------|---------------|-------------|---------|
| **B (chosen)** | Keep single `conversation_id` UUID + add `conversation_type` discriminator | Low — additive only | Message layer barely changes | ✅ |
| A | Two nullable FKs (`private_conversation_id`, `group_conversation_id`) | Medium | Doubles message query logic | ❌ |
| C | Separate `private_messages` / `group_messages` tables | High | Entire message layer duplicated | ❌ |

**Rationale for Option B:** UUIDs are globally unique across both tables — a message's `conversation_id` already unambiguously identifies one conversation. The discriminator just tells you which table to JOIN for auth checks without needing referential integrity enforcement at DB level.

---

### New Ent Schemas

```go
// schema/private_conversation.go
func (PrivateConversation) Fields() []ent.Field {
    return []ent.Field{
        field.UUID("id", uuid.UUID{}).Default(uuid.New),
        field.UUID("user1_id", uuid.UUID{}),
        field.UUID("user2_id", uuid.UUID{}),
        field.String("canonical_name").Unique(),
        field.Time("created_at").Default(time.Now),
    }
}
// Edges: to User (user1, user2)
// Constraints: CHECK (user1_id != user2_id)
// Indexes: user1_id, user2_id (for GetByUserID queries)

// schema/group_conversation.go
func (GroupConversation) Fields() []ent.Field {
    return []ent.Field{
        field.UUID("id", uuid.UUID{}).Default(uuid.New),
        field.String("title").NotEmpty().MaxLen(100),
        field.UUID("created_by", uuid.UUID{}),
        field.Int("max_members").Default(100),
        field.Time("created_at").Default(time.Now),
    }
}
// Edges: to GroupParticipant, to User (created_by)

// schema/group_participant.go
func (GroupParticipant) Fields() []ent.Field {
    return []ent.Field{
        field.UUID("id", uuid.UUID{}).Default(uuid.New),
        field.UUID("conversation_id", uuid.UUID{}),
        field.UUID("user_id", uuid.UUID{}),
        field.Enum("role").Values("admin", "member").Default("member"),
        field.Time("joined_at").Default(time.Now),
    }
}
// Unique index: (conversation_id, user_id)
// Indexes: user_id (for GetByUserID), conversation_id

// schema/message.go (modified)
// ADD: field.Enum("conversation_type").Values("private", "group")
// KEEP: field.UUID("conversation_id", uuid.UUID{}) — single column, no FK constraint
// REMOVE: edge to old Conversation schema
```

---

### Impact Map — What Changes Per File

#### Effort Distribution

```mermaid
pie title Change Effort Distribution
    "Ent Schemas (new + delete)" : 20
    "Conversation Repository" : 35
    "Conversation Handler" : 15
    "DI Wiring (main.go)" : 5
    "Message Service (discriminator)" : 10
    "Realtime Handler (subscribe)" : 5
    "Cache (fallback dispatch)" : 5
    "Tests" : 5
```

#### Files That Change

| File | Impact | Effort |
|------|--------|--------|
| `schema/conversation.go` | **Delete entirely** | — |
| `schema/conversationparticipant.go` | **Delete entirely** | — |
| NEW `schema/private_conversation.go` | Create | Moderate |
| NEW `schema/group_conversation.go` | Create | Moderate |
| NEW `schema/group_participant.go` | Create | Moderate |
| `schema/message.go` | Add `conversation_type` enum, remove old conversation edge | Moderate |
| `conversation/repository.go` | **Near-complete rewrite** — split into Private + Group + Unified facade | Complex |
| `conversation/handler.go` | Dispatch logic for Create/List/Members, simplify Join/Leave | Moderate |
| `conversation/cache.go` | `IsParticipant` fallback dispatches through unified repo | Minimal |
| `message/service.go` | Store `conversation_type` on create, participant check via unified repo | Moderate |
| `message/handler.go` | `IsParticipant` call via unified repo | Minimal |
| `realtime/handler.go` | `IsParticipant` call on subscribe via unified repo | Minimal |
| `cmd/server/main.go` | DI: create both repos, compose unified facade, inject | Moderate |

#### Files That Stay Untouched

- `internal/realtime/hub.go` — routes by UUID, type-agnostic
- `internal/realtime/publisher.go` — publishes to `relay:conversation:{uuid}`
- `internal/realtime/client.go`
- `internal/message/repository.go` — queries by single `conversation_id` (Option B)
- `internal/message/cache.go` — UUID-keyed Redis operations
- `internal/storage/redis/presence.go` — user-keyed, no conversation reference
- `internal/middleware/` — all unchanged
- `internal/auth/` — all unchanged
- `internal/user/` — all unchanged
- `internal/pkg/` — all unchanged
- `internal/config/`

---

### Repository Architecture (Post-Split)

```go
// Unified interface that downstream consumers depend on
type ConversationQuerier interface {
    IsParticipant(ctx context.Context, conversationID, userID uuid.UUID) (bool, error)
    GetParticipants(ctx context.Context, conversationID uuid.UUID) ([]uuid.UUID, error)
}

type PrivateRepository struct { db *ent.Client }
type GroupRepository struct { db *ent.Client }

// Facade — dispatches to correct repo based on conversation type
type UnifiedRepository struct {
    private *PrivateRepository
    group   *GroupRepository
}
```

**Method routing in UnifiedRepository:**

| Method | Private | Group |
|--------|---------|-------|
| `IsParticipant(convID, userID)` | `WHERE (user1_id = ? OR user2_id = ?) AND id = ?` | `EXISTS in group_participants` |
| `GetParticipants(convID)` | Returns `[user1_id, user2_id]` from columns | Queries `group_participants` |
| `GetByUserID(userID)` | `WHERE user1_id = ? OR user2_id = ?` | JOIN `group_participants WHERE user_id = ?` |
| `Create` | `CreatePrivate(canonical, user1, user2)` | `CreateGroup(title, createdBy, members)` |
| `AddParticipant` | **Error** (private is fixed at 2) | Insert into `group_participants` |
| `RemoveParticipant` | **Error** | Delete from `group_participants` |
| `GetFriends(userID)` | Query private_conversations, return other user | N/A |

**Dispatch strategy for `IsParticipant`:**
Since this is the most-called method (every message send, every subscribe), we need it fast. Options:
1. **Try private first, then group** — 2 queries worst case (wasteful)
2. **Cache the conversation type** — lookup once, store in Redis `conv:{uuid}:type` with long TTL
3. **Client sends type** — WebSocket subscribe message includes `conversation_type`

**Recommended: Option 2** — cache `conv:{uuid}:type` on first access (TTL = 24h). This adds 1 Redis GET but avoids 2 DB queries.

---

### Handler Changes

**Create endpoint** — Keep unified `POST /api/conversations` but dispatch internally:

```go
func (h *Handler) Create() http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        var req CreateRequest
        // ... parse body ...
        
        switch req.Type {
        case "private":
            h.createPrivate(w, r, req)
        case "group":
            h.createGroup(w, r, req)
        default:
            writeError(w, 400, "type must be 'private' or 'group'")
        }
    })
}
```

**Join/Leave** — Only accept group conversations (no type check needed, repo enforces):

```go
func (h *Handler) Join() http.Handler {
    // No more: if conv.Type == "private" { return error }
    // GroupRepository.AddParticipant handles it — private repo doesn't have this method
}
```

**List** — Merge results from both repos:

```go
func (h *Handler) List() http.Handler {
    // Query both repos concurrently
    // Merge into unified response DTO with "type" field
    // Sort by created_at DESC
}
```

---

### Migration Strategy

```mermaid
graph TD
    A[Phase 1: Add new schemas + go generate<br/>Additive — no data loss] --> B[Phase 2: Write Go migration script<br/>Copy conversations → private/group tables]
    B --> C[Phase 3: Implement UnifiedRepository<br/>New code reads from new tables]
    C --> D[Phase 4: Update handlers + DI<br/>Wire new repos through main.go]
    D --> E[Phase 5: Update message schema<br/>Add conversation_type column, backfill]
    E --> F[Phase 6: Test everything<br/>E2E + integration tests]
    F --> G[Phase 7: Drop old tables<br/>Remove old schemas, go generate]
```

**Data migration script (Phase 2):**
```go
func MigrateConversations(ctx context.Context, db *ent.Client) error {
    // 1. Query all conversations with type='private'
    //    For each: insert into private_conversations (user1_id, user2_id from participants)
    
    // 2. Query all conversations with type='group'  
    //    For each: insert into group_conversations (title, display_name)
    //    Copy all participants into group_participants with role='member'
    //    Set created_by = first participant (or oldest)
    
    // 3. Backfill messages.conversation_type based on conversation type
    
    // 4. Verify counts match
}
```

---

### Tasks

**Phase 1: Schema (Day 1)**
- [ ] Create `schema/private_conversation.go` with fields + indexes
- [ ] Create `schema/group_conversation.go` with fields + edges
- [ ] Create `schema/group_participant.go` with fields + unique index
- [ ] Add `conversation_type` enum to `schema/message.go`
- [ ] Run `go generate ./internal/domain/ent`
- [ ] Verify auto-migration creates new tables without dropping old

**Phase 2: Migration Script (Day 1-2)**
- [ ] Write `cmd/migrate/main.go` — copies data from old to new tables
- [ ] Add `conversation_type` backfill for existing messages
- [ ] Add verification step (count checks)
- [ ] Test on local DB copy

**Phase 3: Repository Layer (Day 2-3)**
- [ ] Implement `PrivateRepository` (Create, GetByCanonical, GetByUserID, IsParticipant, GetFriends)
- [ ] Implement `GroupRepository` (Create, GetByUserID, IsParticipant, AddParticipant, RemoveParticipant, GetParticipants)
- [ ] Implement `UnifiedRepository` facade (dispatch by conversation type)
- [ ] Add `conv:{uuid}:type` Redis cache for type lookups
- [ ] Update `ParticipantCache` to use `UnifiedRepository`

**Phase 4: Handler + DI (Day 3-4)**
- [ ] Split `Create` handler into `createPrivate` / `createGroup`
- [ ] Update `List` to merge results from both repos
- [ ] Simplify `Join`/`Leave` (group-only, no type check)
- [ ] Update `Members` to dispatch correctly
- [ ] Update `cmd/server/main.go` DI wiring
- [ ] Update `message/service.go` to store conversation_type

**Phase 5: Realtime + Tests (Day 4-5)**
- [ ] Update `realtime/handler.go` subscribe to use unified repo
- [ ] Write unit tests for both repository implementations
- [ ] Write integration tests for IsParticipant dispatch
- [ ] Write E2E tests for private + group flows
- [ ] Performance benchmark: query plans before/after

**Phase 6: Cleanup (Day 5)**
- [ ] Remove old `schema/conversation.go` and `schema/conversationparticipant.go`
- [ ] Run `go generate` to remove old generated code
- [ ] Drop old tables via migration script
- [ ] Update API documentation
- [ ] Update OVERVIEW.md diagrams

---

### Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Breaking API response shape | Frontend breaks | Add `type` field to unified list response DTO — frontend already handles type-based rendering |
| Data migration failure | Data loss | Run on copy first, verify counts, keep old tables until Phase 6 |
| IsParticipant performance regression | Latency on every message | Cache `conv:{uuid}:type` in Redis (24h TTL) — single GET before dispatch |
| Ent auto-migration drops old tables | Data loss | Ent only adds tables/columns by default, never drops. Safe for additive phases. |
| Frontend needs concurrent changes | Blocked release | Keep response format backward-compatible by adding a wrapper DTO that looks like the current format |
| Edge cases in existing data | Migration errors | Handle: convs with 0 participants (delete), convs with 1 participant (treat as private with self, or delete) |

---

## Priority Order

| # | Item | Effort | Impact | Prerequisite |
|---|------|--------|--------|--------------|
| 0 | Write tests for current codebase | 2-3 days | Critical — safety net for all subsequent changes | None |
| 1 | Refresh tokens | 2-3 days | High — enables session management + revocation | Tests |
| 2 | Conversation decoupling | 4-5 days | High — unblocks admin roles, blocking, permissions | Tests + Refresh tokens |

---

## Notes

- Both plans assume tests exist before implementation. Writing tests first ensures we don't break existing functionality during these changes.
- The refresh token implementation should be done before conversation decoupling since it's smaller scope and establishes patterns for Redis-backed features.
- Conversation decoupling is a database schema change that requires careful migration — the Ent auto-migration handles additive changes well but dropping tables requires explicit migration scripts.
- The conversation decoupling plan uses Option B (single conversation_id + discriminator) to minimize blast radius on the message layer. This is the pragmatic production choice — real referential integrity can be enforced at application level via the service layer.
