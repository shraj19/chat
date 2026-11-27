# Architecture Deep Dive

## High-level view

```
┌─────────────────────────────────────────────────────────────────────┐
│                           Clients                                   │
└──────────────────────────────┬──────────────────────────────────────┘
                               │ WebSocket / HTTP
                               ▼
┌─────────────────────────────────────────────────────────────────────┐
│                    Middleware (JWT, CORS, Rate Limit)               │
└──────────────────────────────┬──────────────────────────────────────┘
                               │
              ┌────────────────┼────────────────┐
              ▼                ▼                ▼
        ┌──────────┐    ┌──────────┐    ┌──────────────┐
        │ Auth     │    │ Conv     │    │ WebSocket    │
        │ Handler  │    │ Handler  │    │ Handler      │
        └────┬─────┘    └────┬─────┘    └──────┬───────┘
             │               │                 │
             ▼               ▼                 ▼
        ┌─────────────────────────────────────────────┐
        │              Service Layer                   │
        │  (MessageService, ParticipantCache, etc.)   │
        └──────────────────────┬──────────────────────┘
                               │
              ┌────────────────┼────────────────┐
              ▼                ▼                ▼
        ┌──────────┐    ┌──────────┐    ┌──────────────┐
        │PostgreSQL│    │  Redis   │    │   Hub        │
        │ (durable)│    │ (cache/  │    │ (realtime)   │
        │          │    │  pubsub) │    │              │
        └──────────┘    └──────────┘    └──────────────┘
```

---

## WebSocket concurrency model

Each connection spawns two goroutines:

```
              WebSocket Connection
                     │
         ┌───────────┴───────────┐
         ▼                       ▼
    ┌──────────┐           ┌──────────┐
    │ readPump │           │writePump │
    │          │           │          │
    │ reads    │           │ reads    │
    │ frames   │           │ from     │
    │ from     │           │ send     │
    │ socket   │           │ channel  │
    └────┬─────┘           └────▲─────┘
         │                      │
         │                      │
         ▼                      │
    ┌─────────────────────────────────┐
    │             Hub                  │
    │                                  │
    │  clients map                     │
    │  conversationSubscribers map     │
    │  channels: register, unregister, │
    │            subscribe, broadcast  │
    └─────────────────────────────────┘
```

**readPump**: Blocking read loop. Parses JSON, validates, routes to handler. On any error, exits and triggers unregister.

**writePump**: Reads from client's send channel, writes to socket. Also sends periodic pings. Exits when send channel closes.

**Hub**: Single goroutine, select loop over channels. Owns all subscription maps — no mutex needed because only Hub touches them.

---

## Message flow

### Sending a message

```
1. Client sends:    {"type": "message", "conversation_id": "...", "content": "...", "client_id": "..."}
                           │
                           ▼
2. readPump         parses JSON, calls handleMessage()
                           │
                           ▼
3. Idempotency      Redis SETNX on client_id (5min TTL)
   check                   │
                    ┌──────┴──────┐
                    │             │
                 exists        new
                    │             │
                    ▼             ▼
              return error   continue
                                  │
                                  ▼
4. Auth check       Redis SISMEMBER (is sender in conversation?)
                           │
                    ┌──────┴──────┐
                    │             │
                   no            yes
                    │             │
                    ▼             ▼
              return error   continue
                                  │
                                  ▼
5. Persist          INSERT INTO messages (...) RETURNING id, created_at
                           │
                           ▼
6. Publish          Redis PUBLISH relay:conversation:{id} {json}
                           │
                           ▼
7. Fanout           All server instances receive via Redis subscription
                           │
                           ▼
8. Broadcast        Hub iterates conversationSubscribers[conv_id]
                    sends to each client.send channel
                           │
                           ▼
9. Deliver          writePump reads from channel, writes WebSocket frame
```

### Subscribing to a conversation

```
Client sends:       {"type": "subscribe", "conversation_id": "..."}
                           │
                           ▼
Auth check          Is client a participant? (Redis cache → DB fallback)
                           │
                    ┌──────┴──────┐
                    │             │
                   no            yes
                    │             │
                    ▼             ▼
              (ignored)     Hub.Subscribe()
                                  │
                                  ▼
                    conversationSubscribers[conv_id][client] = true
                    clientSubscriptions[client][conv_id] = true
                                  │
                                  ▼
                    Send ack:  {"type": "subscribe_ack", ...}
```

---

## Data model

```
users
├── id (UUID, PK)
├── username
├── email
└── password_hash

conversations
├── id (UUID, PK)
├── type (private/group)
└── created_at

conversation_participants
├── conversation_id (FK)
├── user_id (FK)
└── joined_at

messages
├── id (UUID, PK)
├── conversation_id (FK)
├── sender_id (FK)
├── content
└── created_at
```

**Key index**: `(conversation_id, created_at DESC, id DESC)` on messages — enables efficient cursor pagination.

---

## Caching strategy

### Participant cache

Problem: Every message send checks "is sender in this conversation?" — that's a DB query per WebSocket frame.

Solution: Cache participant list as a Redis SET.

```
Key:    participant:conv:{conversation_id}
Value:  SET of user UUIDs
TTL:    1 hour
```

- First check: SISMEMBER → miss → load from DB → SADD all members → return
- Subsequent: SISMEMBER → O(1) hit
- On join: SADD to update cache
- On leave: SREM to update cache

### Message cache

Recent messages cached in Redis ZSET for fast history retrieval:

```
Key:    messages:conv:{conversation_id}
Score:  created_at timestamp
Value:  JSON message
TTL:    1 hour
```

Uses `singleflight` to prevent thundering herd on cache miss.

---

## Redis Pub/Sub

For multi-instance deployment:

```
Instance A                      Instance B
    │                               │
    │ client sends message          │
    ▼                               │
 persist to DB                      │
    │                               │
    ▼                               │
 PUBLISH relay:conversation:123     │
    │                               │
    └──────────► Redis ◄────────────┘
                  │
        ┌─────────┴─────────┐
        ▼                   ▼
   Instance A            Instance B
   subscriber            subscriber
        │                   │
        ▼                   ▼
   local Hub             local Hub
   broadcasts            broadcasts
```

If Redis is unavailable, falls back to LocalPublisher — messages only broadcast within the same instance.

---

## Failure handling

| Failure | Impact | Recovery |
|---------|--------|----------|
| Client disconnects | readPump exits | Defer unregisters from Hub, closes connection |
| PostgreSQL down | Message writes fail | Return error to client, don't broadcast |
| Redis down | No cross-instance fanout, no caching | Fall back to local-only, direct DB checks |
| Backend crash | All connected clients drop | Clients reconnect to another instance, fetch history |

---

## Dependency injection & testability

Handlers depend on **interfaces**, not concrete types. This enables unit testing with mocks.

```
┌─────────────────────────────────────────────────────────────────────┐
│                        Handler Layer                                 │
│  user.Handler      conversation.Handler      message.Handler        │
│       │                    │                       │                │
│       ▼                    ▼                       ▼                │
│  UserStore           ConversationStore       MessageLister          │
│  TokenMaker          UserGetter              ParticipantChecker     │
│  (interfaces)        PresenceTracker         MsgCache               │
│                      ParticipantCacheWriter  (interfaces)           │
└─────────────────────────────────────────────────────────────────────┘
                               │
                               ▼
┌─────────────────────────────────────────────────────────────────────┐
│                    Concrete Implementations                          │
│  *Repository (Ent)    *ParticipantCache (Redis)    *PresenceStore   │
└─────────────────────────────────────────────────────────────────────┘
```

**Why interfaces at consumer side**: Go idiom — the package that uses a dependency defines the interface it needs. Implementations satisfy interfaces implicitly.

**Shared interfaces**: When multiple packages need the same interface (e.g., `ParticipantChecker`), it lives in `domain/interfaces.go`.
