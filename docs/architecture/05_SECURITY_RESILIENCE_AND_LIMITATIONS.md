# Limitations & What I'd Improve

Honest assessment of current weaknesses. Good interviewers ask "what would you do differently?" — here's my answer.

---

## Security

### What's implemented

- Passwords: bcrypt hash, entropy validation
- Auth: JWT with signature verification
- SQL: 100% parameterized queries via Ent (no injection)
- CORS: Origin whitelist
- WebSocket: Origin header validation on upgrade
- Rate limiting: Redis sliding window on login, signup, and API endpoints

### What's missing

| Gap | Risk | Fix |
|-----|------|-----|
| No JWT blacklist | Can't instantly ban users | Check Redis blacklist on sensitive ops |
| No CSRF token for WS | WebSocket hijacking possible | Issue single-use ticket for upgrade |
| No input sanitization | XSS if frontend trusts content | Sanitize on output or store sanitized |

---

## Resilience

### Current failure handling

```
PostgreSQL down → writes fail, return error to client
Redis down      → fall back to local-only mode
Server crash    → clients reconnect, fetch history
```

### Gaps

**Message delivery isn't atomic**

Current flow:
1. Write to PostgreSQL ✓
2. Publish to Redis Pub/Sub
3. Broadcast to clients

If step 2 fails (server crashes, Redis blip), the message is persisted but not delivered. Users see it on refresh but not in real-time.

**Fix**: Transactional outbox pattern. Write message + outbox row in same transaction. Background worker publishes from outbox, marks as delivered.

**No retry on failed broadcasts**

If a client's send buffer is full, we disconnect them. No retry, no notification that they missed messages.

**Fix**: Track "last delivered" per client. On reconnect, send missed messages.

---

## Current limitations

### Single-node default

If `REDIS_ADDR` isn't set, the app uses `LocalPublisher`. Messages only broadcast within that instance. Easy to misconfigure in production.

**Fix**: Fail loudly if Redis is expected but unavailable, or require explicit opt-in for local-only mode.

### No offline support

No tracking of message delivery status (`sent`, `delivered`, `read`). No queueing for offline users.

**Fix**: Add `message_receipts` table. Queue messages for offline users, deliver on reconnect.

### No end-to-end encryption

Messages stored in plaintext. Server can read everything.

**Fix**: Client-side encryption with key exchange. Server only sees ciphertext.

### Database is the bottleneck

Every message is a synchronous INSERT. At high throughput, PostgreSQL becomes the limit.

**Fix**: 
- Batch writes (buffer messages, bulk insert periodically)
- Write-ahead log pattern (append to fast store, async persist)
- Sharding by conversation_id

---

## What I'd do differently

### Context propagation from day one

I use `context.Background()` everywhere. No cancellation when clients disconnect, no timeout protection, no tracing. Adding observability now means threading context through every function.

**Lesson**: Start with context. It's easy to ignore and painful to add later.

### Structured error types

Errors are mostly `fmt.Errorf` strings. Hard to distinguish "not found" from "unauthorized" from "internal error" programmatically.

**Fix**: Define error types or use error codes. Return appropriate HTTP status based on error type, not string matching.

### Better test isolation from the start

Spent hours debugging flaky tests caused by shared database state. The fix (explicit schema in queries) was simple but finding it was painful.

**Lesson**: Design for test isolation upfront. Explicit is better than implicit.

---

## If I had more time

1. **Transactional outbox** for guaranteed delivery
2. **Message receipts** (delivered/read status)
3. **Context propagation** + OpenTelemetry tracing
4. **Proper error types** instead of string errors
5. **Load testing** to find actual breaking point
6. **JWT blacklist** for instant session revocation
