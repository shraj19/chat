# Relay — Development Roadmap

**Last updated:** 2026-10-16

---

## Completed ✅

- [x] Core chat (users, conversations, messages)
- [x] JWT authentication
- [x] WebSocket real-time messaging
- [x] Redis pub/sub for multi-instance
- [x] Participant caching (Redis SET)
- [x] Message caching (Redis ZSET)
- [x] Rate limiting (login, signup, API, WebSocket)
- [x] Prometheus metrics
- [x] SOLID refactoring (interfaces for testability)

---

## Next Up

### 1. Refresh Tokens
**Why:** Current JWT expires in 24h, no way to revoke sessions.

**Plan:**
- Access token: 15 min
- Refresh token: 7 days (stored in Redis)
- Token rotation with family tracking (detect theft)
- Endpoints: `/api/auth/refresh`, `/api/auth/revoke`

### 2. Context Propagation
**Why:** `context.Background()` everywhere — no cancellation, no tracing.

**Plan:**
- readPump creates context, cancels on disconnect
- Pass context through handleMessage → service → repo
- Add timeouts for Redis/DB calls

### 3. Handler Tests
**Why:** Interfaces extracted, now can write unit tests with mocks.

**Plan:**
- user.Handler tests
- conversation.Handler tests  
- message.Handler tests
- No Docker required (mock dependencies)

---

## Future (Not Committed)

| Feature | Purpose |
|---------|---------|
| Transactional outbox | Guaranteed message delivery |
| Read receipts | delivered/read status |
| OpenTelemetry tracing | Distributed tracing |
| E2E encryption | Client-side encryption |
| Anonymous matching | Interest-based user matching |

---

## Tech Debt

| Issue | Impact |
|-------|--------|
| `realtime.Handler` still has concrete deps | Can't unit test |
| No JWT blacklist | Can't instantly revoke sessions |
| No input sanitization | XSS risk if frontend trusts content |
