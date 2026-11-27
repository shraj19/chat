# Technical Decisions

Every architectural choice has tradeoffs. Here's what I chose, what I considered, and why.

---

## Language: Go

**Chose**: Go 1.25

**Considered**: Node.js, Python, Java

**Why Go**:
- Goroutines start at 2KB stack. Can handle 50k+ WebSocket connections with ~100MB RAM.
- Channels make the Hub pattern clean — no manual locking for subscription maps.
- Static typing catches bugs at compile time.
- Single binary deployment.

**Tradeoff**: Less ecosystem for ORMs and metaprogramming. More verbose error handling.

---

## Database: PostgreSQL with Ent

**Chose**: PostgreSQL with Ent ORM

**Considered**: MongoDB, raw pgx, GORM

**Why Postgres + Ent**:
- Chat needs relational integrity: "Is user X in conversation Y?" requires a join or foreign key.
- ACID transactions for creating conversations with multiple participants atomically.
- Ent provides compile-time type safety — if I reference a field that doesn't exist, it fails to compile.
- Cursor pagination with composite indexes is fast and well-understood.

**Why Ent over raw pgx**: Type-safe generated code, schema-as-code, automatic migrations. For 4 entities it's arguably overkill — GORM would've been simpler — but Ent shines as schemas grow.

**Tradeoff**: Horizontal sharding is harder than NoSQL. Would need Citus or application-level sharding at scale.

---

## Real-time transport: Redis Pub/Sub

**Chose**: Redis Pub/Sub for multi-instance fanout

**Considered**: Kafka, NATS, in-memory only

**Why Redis Pub/Sub**:
- Sub-millisecond latency for real-time delivery.
- Simple — no partition management, no Zookeeper.
- Already using Redis for caching, so no new infrastructure.

**Tradeoff**: At-most-once delivery. If a server loses Redis connection mid-publish, that message is lost from Pub/Sub. But it's still in PostgreSQL — clients fetch history on reconnect.

**Why not Kafka**: Overkill for chat. Kafka is for durable event streams where every message matters. For real-time fanout to connected clients, fire-and-forget is fine. Persistence is PostgreSQL's job.

---

## Auth: Stateless JWT

**Chose**: JWT in HTTP cookies, validated on every request

**Considered**: Server-side sessions in Redis

**Why JWT**:
- Any server instance can validate without hitting a session store.
- Simpler horizontal scaling.
- Cookie-based means browser handles storage and CSRF protection.

**Tradeoff**: Can't instantly revoke a JWT. If a user is banned, their token is valid until expiration. Fix: add a Redis blacklist and check it on sensitive operations.

---

## Hub pattern: Single goroutine with channels

**Chose**: All subscription maps owned by one goroutine, accessed via channels

**Considered**: sync.RWMutex on maps, actor model library

**Why channels**:
- No lock contention — only one goroutine touches the maps.
- Easy to reason about: if it's in the select loop, it's serialized.
- Matches Go's "share memory by communicating" philosophy.

**Tradeoff**: All operations funnel through one goroutine. If processing is slow, the channel backs up. Works fine for chat — each operation is just a map insert/delete.

---

## Rate limiting: Token bucket + sliding window

**Chose**: 
- Token bucket (in-memory) for WebSocket frames
- Sliding window (Redis) for REST endpoints

**Why two approaches**:
- WebSocket rate limiting needs to be fast — can't hit Redis for every frame. Token bucket runs entirely in RAM.
- REST rate limiting needs to be distributed — same user hitting different servers should share a limit. Redis sliding window handles this.

**Token bucket** allows bursts (5 quick messages) while enforcing average rate (2/sec).

**Sliding window** tracks exact timestamps, preventing edge-case abuse at window boundaries that fixed-window counters allow.

**Tradeoff**: Sliding window uses more Redis memory (stores timestamps, not just counts).

---

## Caching: Redis SET for participants, ZSET for messages

**Chose**: 
- SET per conversation for participant membership
- ZSET per conversation for recent messages

**Why SET for participants**:
- SISMEMBER is O(1) — instant membership check.
- SADD/SREM for incremental updates on join/leave.
- 1-hour TTL, repopulates on miss.

**Why ZSET for messages**:
- Score by timestamp enables range queries for pagination.
- Can fetch "last 50 messages" or "messages since timestamp X" efficiently.
- Bounded size — trim old messages.

**Tradeoff**: Two sources of truth (cache and DB). Cache is write-through with TTL, so staleness is bounded. Participant cache updates synchronously on join/leave to stay consistent.

---

## Summary table

| Decision | Chose | Tradeoff accepted |
|----------|-------|-------------------|
| Language | Go | Less ORM ecosystem, verbose errors |
| Database | PostgreSQL + Ent | Harder to shard horizontally |
| Pub/Sub | Redis | At-most-once delivery (durability via DB) |
| Auth | JWT | Can't instantly revoke without blacklist |
| Hub sync | Channels | Single goroutine bottleneck (fine for chat) |
| WS rate limit | Token bucket | Per-instance only, not distributed |
| REST rate limit | Sliding window | More Redis memory than fixed window |
| Participant cache | Redis SET | Must keep in sync on join/leave |
| DI pattern | Interfaces at consumer | Slight indirection, but enables testing |

---

## Dependency injection: Interfaces at consumer side

**Chose**: Handlers depend on interfaces, not concrete types

**Considered**: Concrete dependencies, wire/dig framework

**Why interfaces**:
- Unit tests inject mocks without needing Docker/database
- Interface Segregation — consumers define only what they need
- Go's implicit interface satisfaction means no changes to implementations

**Example**:
```go
// Handler defines what it needs
type UserStore interface {
    GetByID(ctx, id) (*User, error)
    Create(ctx, ...) (*User, error)
}

// Concrete *Repository implements it implicitly
type Handler struct {
    userStore UserStore  // interface, not *Repository
}
```

**Tradeoff**: Extra indirection. But the testability gain is worth it — handler tests run in milliseconds without containers.
