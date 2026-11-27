# Project Overview

## The 30-second pitch

> "Relay is a real-time chat backend I built in Go. It handles WebSocket connections, persists messages to PostgreSQL, and uses Redis Pub/Sub to broadcast across multiple server instances. The interesting parts are the caching layer — participant membership cached in Redis to avoid a DB hit on every message — and the idempotency handling for unreliable connections."

## The 2-minute version

> "I built Relay to understand distributed systems patterns at a practical level — not just reading about them, but implementing caching, pub/sub, rate limiting, and idempotency in a real codebase.
>
> The architecture splits persistence from real-time delivery. PostgreSQL stores everything durably — users, conversations, messages. For real-time, each WebSocket connection gets two goroutines: one reading frames, one writing. A central Hub manages subscriptions and broadcasts without locks, using Go channels.
>
> The part I'm most interested in is the caching. Every message send needs to check if the sender is in the conversation. That's a database query per frame — way too slow. So I cache the participant list in a Redis SET. First request loads from DB and populates the cache; subsequent checks are O(1) SISMEMBER calls. Cache updates incrementally when people join or leave.
>
> For multi-instance deployment, I use Redis Pub/Sub. When a message is saved, it's published to a channel. Every server instance subscribes and broadcasts to its local connections. If Redis goes down, the app falls back to local-only delivery — single-node still works."

## The 5-minute walkthrough

When asked "walk me through the architecture":

**1. Connection setup**

User logs in via REST, gets a JWT cookie. When they open the WebSocket, the upgrade request goes through JWT middleware. If valid, we create a Client struct, register it with the Hub, and spawn read/write goroutines.

**2. Subscribing to conversations**

Client sends `{"type": "subscribe", "conversation_id": "..."}`. Handler checks if they're a participant (Redis cache, falls back to DB). If yes, Hub adds them to the subscriber map for that conversation.

**3. Sending a message**

Client sends a message frame. Handler:
- Checks idempotency key (Redis SETNX) — if we've seen this `client_id` in the last 5 minutes, reject as duplicate
- Checks participant membership (Redis SISMEMBER)
- Inserts into PostgreSQL
- Publishes to Redis Pub/Sub

**4. Receiving a message**

Redis Pub/Sub delivers to all server instances. Each Hub receives the message and iterates its local subscriber map, pushing to each client's send channel. The write goroutine picks it up and sends the WebSocket frame.

**5. Disconnection**

Read goroutine exits (network error, client closes). Defer block unregisters from Hub, cleans up subscription maps. Hub closes the send channel, write goroutine exits.

## What makes it interesting

| Feature | Why it matters |
|---------|----------------|
| Participant caching | Avoids DB query on every message — O(1) Redis lookup instead |
| Idempotency keys | Safe retries on flaky connections without duplicate messages |
| Redis Pub/Sub | Multi-instance fanout without a full message queue |
| Graceful fallback | Redis down → local-only mode, still works single-node |
| Channel-based Hub | No mutex contention — all map access in one goroutine |
