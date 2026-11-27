# Architecture Decisions

Key decisions with context and tradeoffs. Interview reference.

---

## 1. Ent over GORM

**Context:** Need an ORM for PostgreSQL with 4 entities.

**Decision:** Use Ent (code-generated ORM).

**Why:**
- Compile-time type safety — wrong field name fails build, not runtime
- Schema-as-code with auto-migration
- Clean edge (relationship) handling

**Tradeoff:** Overkill for 4 entities. GORM would've been simpler. Ent shines with complex graphs.

---

## 2. Redis SET for Participant Cache

**Context:** Every message send checks "is sender in this conversation?" — DB query per WebSocket frame is too slow.

**Decision:** Cache participants as Redis SET per conversation.

**Why:**
- `SISMEMBER` is O(1)
- `SADD`/`SREM` for incremental updates on join/leave
- No serialization — native set operations

**Tradeoff:** Two sources of truth. Must update cache on join/leave. 1hr TTL bounds staleness.

---

## 3. Single Hub Goroutine (Channel Pattern)

**Context:** Hub manages subscription maps accessed by many WebSocket connections.

**Decision:** One goroutine owns all maps, communicates via channels.

**Why:**
- No mutex contention — only one goroutine touches maps
- Easy to reason about — if it's in the select loop, it's serialized
- Go idiom: "share memory by communicating"

**Tradeoff:** All operations funnel through one goroutine. Fine for chat — each op is just map insert/delete.

---

## 4. Interfaces at Consumer Side

**Context:** Handlers had concrete dependencies (`*Repository`), blocking unit tests.

**Decision:** Define interfaces where they're used, not where implemented.

**Why:**
- Go idiom — consumer defines what it needs
- Interface Segregation — each consumer's interface is minimal
- Implementations satisfy interfaces implicitly

**Tradeoff:** Same interface may be redefined in multiple places. Shared ones go in `domain/interfaces.go`.

---

## 5. Redis Pub/Sub over Kafka

**Context:** Need cross-instance message fanout for multi-server deployment.

**Decision:** Use Redis Pub/Sub.

**Why:**
- Sub-millisecond latency
- Already using Redis for caching — no new infrastructure
- Simple — no partitions, no Zookeeper

**Tradeoff:** At-most-once delivery. If server loses Redis mid-publish, message lost from pub/sub. But it's in PostgreSQL — clients fetch history on reconnect.

---

## 6. JWT in Cookies (Stateless Auth)

**Context:** Need authentication for REST and WebSocket.

**Decision:** JWT stored in HttpOnly cookie, validated on every request.

**Why:**
- Any server can validate without session store
- Browser handles storage
- Works for both REST and WS upgrade

**Tradeoff:** Can't instantly revoke. Need Redis blacklist for instant logout (not yet implemented).

---

## 7. Store over Repository (Naming)

**Context:** Friend said "Repository sounds like git repo."

**Decision:** Use `Store` for data access interfaces.

**Why:**
- Shorter (5 vs 10 chars)
- Clear meaning — "where data is stored"
- Used by Kubernetes, Prometheus

**Tradeoff:** None. Same pattern, better name.

---

## 8. Sliding Window for REST, Token Bucket for WebSocket

**Context:** Need rate limiting for both REST endpoints and WebSocket frames.

**Decision:** 
- REST: Redis sliding window (distributed, accurate)
- WebSocket: In-memory token bucket (fast, per-connection)

**Why:**
- REST rate limits must work across server instances → Redis
- WS frames are high-frequency, can't hit Redis per frame → in-memory
- Token bucket allows bursts while enforcing average rate

**Tradeoff:** WS rate limits are per-instance, not global. Acceptable for chat.

---

## 9. Single Conversation Table with Type Enum

**Context:** Have private (1:1) and group conversations.

**Decision:** Single `conversations` table with `type` enum (private/group).

**Why:**
- Simpler queries — no JOINs or UNIONs for shared features
- Works at current scale

**Tradeoff:** At WhatsApp scale, would denormalize to per-user inbox. Documented for interview.
