# Interview Q&A

Quick answers for common questions. Practice saying these out loud — interviewers want fluency, not perfection.

---

## Go & Concurrency

**Q: How do you handle concurrent WebSocket connections?**

Each connection gets two goroutines — readPump for incoming frames, writePump for outgoing. A single Hub goroutine manages all subscriptions via channels. This keeps socket I/O separate from coordination logic.

**Q: How do you prevent data races on shared state?**

The Hub owns all subscription maps and only accesses them inside its own goroutine — no mutex needed. For per-client state like `lastActive`, I use a mutex on the Client struct. Channels for coordination, mutexes for simple shared fields.

**Q: What happens with slow clients?**

Each client has a buffered send channel (256 messages). When Hub broadcasts, it does a non-blocking send. If the buffer is full, the client is too slow — Hub disconnects them immediately instead of blocking everyone else.

**Q: Why Ent instead of GORM or raw SQL?**

Ent generates typed Go code from schemas. If I reference a field that doesn't exist, it fails to compile — not at runtime. GORM uses struct tags and reflection, so errors appear at runtime. For this schema size, GORM would've been simpler, but Ent shines with complex relationships.

---

## Real-time & WebSockets

**Q: How do you authenticate WebSocket connections?**

The upgrade request goes through JWT middleware first. It validates the token, extracts the user ID, and puts it in the request context. The WebSocket handler reads from context — if there's no user, we reject before upgrading.

**Q: How do you handle disconnections?**

readPump has a defer that unregisters the client from Hub and closes the connection. Hub removes the client from all subscription maps and closes their send channel. writePump sees the closed channel and exits. Clean teardown, no leaks.

**Q: What about network drops without a clean close?**

writePump sends pings every 54 seconds. readPump sets a read deadline of 60 seconds and resets it on pong. If the network silently dies, the deadline expires and readPump exits, triggering cleanup.

**Q: How do you guarantee message ordering?**

Within one server, Go channels are FIFO. For multi-instance, messages have timestamps and sequence info from PostgreSQL. If a client receives out of order, they can sort locally or request history.

---

## Database & Caching

**Q: Why cursor pagination instead of OFFSET/LIMIT?**

OFFSET 10000 makes PostgreSQL scan and discard 10,000 rows. With cursor pagination using `WHERE (created_at, id) < ($1, $2)`, it's an index seek — O(log N) regardless of how deep you page.

**Q: What does Redis do in this system?**

Three things: participant cache (SET per conversation for O(1) membership checks), Pub/Sub (cross-instance message fanout), and presence (online/offline status with TTL).

**Q: How do you handle cache invalidation?**

Participant cache updates incrementally — SADD on join, SREM on leave. Message cache is write-through with a 1-hour TTL. For thundering herd on cache miss, I use singleflight to dedupe concurrent requests into one DB call.

---

## Scaling

**Q: How would you scale to 100k connections?**

Multiple backend instances behind a load balancer. Redis Pub/Sub handles cross-instance fanout. Each server can handle 10-50k connections depending on message rate. OS tuning (ulimit) for file descriptors.

**Q: What if Redis goes down?**

The app falls back to local-only mode. In-memory participant checks (direct DB), no cross-instance fanout. Single-node still works. When Redis comes back, caches repopulate on demand.

**Q: What's the bottleneck?**

Database writes. Every message is an INSERT. For higher throughput, I'd batch writes or use a write-ahead log pattern. The real-time fanout is cheap — it's just memory and network.

---

## Tradeoffs & Decisions

**Q: Why Redis Pub/Sub instead of Kafka?**

For chat, fire-and-forget fanout is fine. If someone's offline, they fetch history on reconnect. Kafka adds operational complexity (Zookeeper, partitions, disk storage) for durability we don't need at the transport layer — PostgreSQL handles durability.

**Q: Why JWT instead of server-side sessions?**

Stateless authentication. Any server instance can validate a JWT without hitting a session store. Tradeoff: revocation is harder — I'd need a Redis blacklist for instant logout.

**Q: What's the biggest weakness?**

Message persistence happens before broadcast. If the DB write succeeds but the server crashes before publish, the message is saved but not delivered. Users won't see it until refresh. Fix: transactional outbox pattern.

---

## Debugging & War Stories

**Q: Tell me about a hard bug you debugged.**

Had flaky tests — passed individually, failed on `go test ./...`. Turned out to be schema isolation. Tests used `SET search_path` for PostgreSQL schemas, but the connection pool could execute queries on any connection. Different connections had different search paths. Fixed by putting the schema name directly in every query: `SELECT * FROM "test_123".users` instead of relying on connection state.

**Q: What would you do differently?**

Start with context propagation from day one. I use `context.Background()` everywhere right now — no cancellation, no tracing. Adding observability later means threading context through every function. Should have done it upfront.



---

## Architecture & SOLID Principles

**Q: How do you structure your Go code for testability?**

I depend on interfaces, not concrete types. Handlers accept interfaces like `UserStore` instead of `*Repository`. This lets me inject mocks in tests without needing a real database. The concrete implementations satisfy the interfaces implicitly — no `implements` keyword needed in Go.

**Q: Why define interfaces at the consumer side?**

Go idiom. The package that *uses* a dependency defines the interface it needs. This follows Interface Segregation — each consumer defines only the methods it actually calls. The implementation doesn't need to know about the interface.

**Q: How do you organize shared interfaces?**

When multiple packages need the same interface, I put them in a `domain/interfaces.go` file. For example, `UserStore` is used by both `user` and `conversation` packages. Single-package interfaces stay in that package.

**Q: Why "Store" instead of "Repository"?**

Same pattern, less jargon. "Store" is shorter, clearer, and doesn't collide with "git repo." Kubernetes uses "Store" throughout. The pattern is the same — abstract data access behind an interface.

**Q: Why separate Reader/Writer interfaces?**

Interface Segregation Principle. A handler that only reads users depends on `UserReader`, not the full `UserStore`. Smaller interfaces are easier to mock and make dependencies explicit. You compose them: `UserStore` embeds `UserReader` and `UserWriter`.

---

## Go Naming Conventions

**Q: Why are your method names so short? Just `Create`, `GetByID`?**

The receiver type provides context. When I call `userStore.Create()`, "user" is already in the name. Adding it again — `userStore.CreateUser()` — is stuttering. Go's style guide explicitly warns against this.

**Q: When would you add a prefix?**

Only when the type is generic. If I had one `Store` handling users, conversations, and messages, I'd need `CreateUser`, `CreateConversation`, etc. But with domain-specific types like `UserStore`, the type name provides the context.

**Q: How do you name interface fields in structs?**

Match the purpose, not the type. I use `userStore` not `store`, and `presenceTracker` not `presence`. At the call site, `h.userStore.GetByID()` is immediately clear. `h.store.GetByID()` makes you check the type.

---

## GraphQL vs REST

**Q: Why REST + WebSocket instead of GraphQL?**

GraphQL solves problems I don't have. It's great when multiple clients need different data shapes — mobile vs web vs TV. I have one React frontend that I control. GraphQL would add schema definitions, resolvers, DataLoader for N+1, and a heavier client. REST is simpler when you own both ends.

**Q: What about GraphQL subscriptions for real-time?**

Raw WebSocket gives me more control. GraphQL subscriptions add another abstraction layer. For chat, I need custom connection lifecycle (presence, typing indicators, read receipts). WebSocket lets me define exactly the protocol I need.

---

## Schema Design

**Q: Why a single Conversation table with a type enum?**

Simpler queries. `WHERE type = 'private'` is easy. Separate tables would need JOINs or UNIONs for features that apply to all conversations. At WhatsApp scale, I'd denormalize to per-user inbox and partition by user_id — but that's premature for current scale.

**Q: Why Ent instead of GORM?**

Compile-time type safety. Ent generates typed code from schemas — if I reference a field that doesn't exist, it fails to compile. GORM uses struct tags and reflection, so errors appear at runtime. For a 4-entity schema, GORM would've been simpler — Ent shines with complex graphs.
