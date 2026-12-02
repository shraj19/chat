# Architecture Evolution: Exploring MongoDB for Message Persistence and Returning to PostgreSQL

**Project:** Relay — Real-time Chat Application  
**Decision:** PostgreSQL as the single source of truth for durable application data  
**Status:** Accepted  
**Scope:** Message persistence, database consistency, and event delivery architecture

---

# 1. Background

Relay is a real-time chat application supporting direct messaging and group conversations.

The backend uses:

- Go for application logic.
- PostgreSQL for relational application data.
- Redis for presence, caching, Pub/Sub and other low-latency operations.
- WebSockets for real-time communication.

Initially, PostgreSQL handled all durable application data, including messages.

As the messaging architecture evolved, we introduced MongoDB specifically for message persistence while retaining PostgreSQL for users, conversations, groups and memberships.

This created a polyglot persistence architecture.

The decision was intentional: explore whether a document database could provide useful advantages for a high-volume messaging workload.

However, after examining the actual data model, access patterns and consistency requirements, we decided to return to PostgreSQL-only persistence.

This document explains that evolution and the reasoning behind the final architecture.

---

# 2. Initial Architecture: PostgreSQL + Redis

The original architecture was relatively simple.

| Component | Responsibility |
|---|---|
| PostgreSQL | Users, conversations, groups, memberships and messages |
| Redis | Presence, Pub/Sub, caching and rate limiting |
| Go backend | Business logic, authorization and message processing |
| WebSockets | Real-time client communication |

PostgreSQL was the source of truth.

Redis handled ephemeral and real-time operations.

The message lifecycle was conceptually:

1. Client sends a message.
2. Backend authenticates the user.
3. Backend verifies conversation membership.
4. Message is persisted in PostgreSQL.
5. Redis Pub/Sub distributes the event to other server instances.
6. Connected clients receive the message.

This architecture had an important property: message persistence and relational metadata could be managed within the same transactional database.

However, we wanted to investigate whether a specialized document database would be more appropriate for message storage.

---

# 3. Why We Explored MongoDB

Messaging workloads have characteristics that make document databases worth investigating.

### 3.1 Append-heavy workload

Messages are predominantly inserted and retrieved chronologically.

Typical operations:

- Insert a message.
- Fetch recent messages.
- Fetch older messages.
- Retrieve the latest message.
- Paginate through conversation history.

Unlike highly relational business data, message content is relatively self-contained.

### 3.2 Independent message storage

Messages can be logically separated from users, groups and conversation metadata.

A message primarily needs:

- Message ID
- Sender ID
- Parent conversation ID
- Content
- Creation timestamp
- Client-generated idempotency identifier

This made a document-oriented representation appear reasonable.

### 3.3 Independent scaling

We also wanted to explore whether message storage could eventually scale independently from the rest of the relational application.

For a sufficiently large messaging system, separating storage workloads can be useful.

### 3.4 Learning objective

There was also an engineering learning objective: understand the practical consequences of using multiple persistence technologies rather than assuming one database is always appropriate.

The decision was therefore both architectural exploration and an opportunity to understand polyglot persistence.

---

# 4. Intermediate Architecture: PostgreSQL + MongoDB + Redis

We introduced MongoDB for DM and group message persistence.

The responsibilities became:

| Component | Responsibility |
|---|---|
| PostgreSQL | Users, DMs, groups, memberships and conversation metadata |
| MongoDB | Message documents, history, pagination and latest-message retrieval |
| Redis | Presence, Pub/Sub, caching and rate limiting |

The application now had two databases with different responsibilities.

### Logical message document

A representative document looked conceptually like this:

```json
{
  "_id": "message-id",
  "dm_id": "optional-dm-id",
  "group_id": "optional-group-id",
  "sender_id": "user-id",
  "content": "Hello",
  "created_at": "timestamp"
}
```

A message belonged to either a direct conversation or a group.

### Repository abstraction

We retained a domain-level message repository interface.

Conceptually:

```go
type MessageRepository interface {
    Create(ctx context.Context, message *Message) error

    FindByDMID(
        ctx context.Context,
        dmID uuid.UUID,
        before *MessageCursor,
        limit int,
    ) ([]*Message, error)

    FindByGroupID(
        ctx context.Context,
        groupID uuid.UUID,
        before *MessageCursor,
        limit int,
    ) ([]*Message, error)

    GetLatestByDMID(
        ctx context.Context,
        dmID uuid.UUID,
    ) (*Message, error)

    GetLatestByGroupID(
        ctx context.Context,
        groupID uuid.UUID,
    ) (*Message, error)
}
```

The intention was to keep the application service independent of the underlying persistence implementation.

This abstraction made the eventual database replacement more manageable.

---

# 5. What We Learned from the MongoDB Architecture

MongoDB was not inherently unsuitable.

It provided a natural document representation and could support the required message queries.

The problem was not whether MongoDB could store messages.

The important question became:

**Did using MongoDB provide enough architectural value to justify the additional consistency and operational complexity?**

The answer for our current requirements was no.

## 5.1 Cross-database consistency

The biggest issue was that message persistence and conversation metadata belonged to different databases.

Consider sending a message.

The operation involved:

1. Validating membership using PostgreSQL.
2. Inserting the message into MongoDB.
3. Updating the conversation's last-message metadata in PostgreSQL.
4. Publishing the message event through Redis.

MongoDB and PostgreSQL cannot participate in one ordinary ACID transaction.

This creates partial-failure scenarios.

### Example: Message insertion succeeds, metadata update fails

1. MongoDB successfully stores the message.
2. PostgreSQL fails while updating the conversation's latest-message metadata.
3. The message exists.
4. The conversation metadata is stale.

The system now needs recovery logic.

Possible solutions include:

- Retry mechanisms.
- Reconciliation workers.
- Sagas.
- Idempotent operations.
- Explicit consistency guarantees.

These are legitimate distributed-systems techniques, but they introduce complexity.

## 5.2 Dual-write problem

Another problem appears when writing to a database and publishing an event.

Suppose:

1. Message insertion succeeds.
2. Redis publication fails.

The message is durable, but connected clients may not receive the real-time event.

Alternatively, publishing before committing the message could cause clients to observe an event for a message that ultimately fails to persist.

This problem exists even with a single database and Redis.

However, using multiple databases adds another independent failure boundary.

The transactional outbox pattern became an attractive solution:

- Persist the message and an outbox event in one PostgreSQL transaction.
- Publish the event asynchronously.
- Retry failed publication.
- Make consumers tolerate duplicate events.

This provides a much cleaner consistency boundary.

## 5.3 Idempotency became more important

Message sending must tolerate network retries.

A client might send a message successfully, lose the response, and retry the same request.

Without idempotency, duplicate messages can appear.

The desired behavior:

- Same sender and same client message ID with identical payload: return the original message.
- Same sender and same client message ID with different payload: reject the request.
- Different senders can use the same client message ID.

A PostgreSQL partial unique index can enforce uniqueness:

```sql
CREATE UNIQUE INDEX messages_sender_client_msg_unique
ON messages (sender_id, client_msg_id)
WHERE client_msg_id IS NOT NULL;
```

The database constraint is important because application-level check-then-insert logic is vulnerable to concurrent requests.

Having messages and related relational state in PostgreSQL also makes it easier to include message creation and metadata changes in one transaction.

## 5.4 Operational complexity

Using two databases also means maintaining:

- Two database connections and configurations.
- Two backup and recovery procedures.
- Two monitoring surfaces.
- Two migration systems.
- Two integration-test environments.
- Cross-database failure handling.
- More complicated local development and deployment.

This overhead is justified when separate databases solve meaningful workload or scaling problems.

We did not yet have evidence that our application required that separation.

---

# 6. Evaluating the Actual Workload

The final decision should be based on actual application requirements rather than assumptions about database scalability.

Our message workload currently consists primarily of:

| Operation | Requirement |
|---|---|
| Message creation | Durable insertion |
| Message history | Chronological retrieval |
| Pagination | Efficient keyset pagination |
| Latest message | Efficient latest-record lookup |
| Idempotency | Duplicate request prevention |
| Authorization | DM/group membership validation |
| Metadata update | Last-message information |
| Real-time delivery | Redis Pub/Sub |
| Message ordering | Deterministic ordering |

PostgreSQL handles these requirements well.

The workload does not currently require:

- Highly variable message document schemas.
- Independent message-store sharding.
- A separate distributed storage cluster.
- Database-specific document processing.
- Independent message retention infrastructure.

MongoDB could still be appropriate if those requirements emerge.

But adopting it before they exist creates complexity without a demonstrated benefit.

---

# 7. Final Architecture: PostgreSQL + Redis

We decided to return to a single relational source of truth for durable application state.

| Component | Responsibility |
|---|---|
| PostgreSQL | Users, DMs, groups, memberships, messages, idempotency and outbox |
| Redis | Presence, Pub/Sub, caching and rate limiting |
| Object storage | Future media and file attachments |
| Go backend | Business logic, authorization and orchestration |
| WebSockets | Real-time communication |

### Why this is better for the current system

1. All durable chat state is stored in one database.
2. Message insertion and conversation metadata updates can be atomic.
3. Idempotency can be enforced through database constraints.
4. Relational authorization remains close to the data it protects.
5. Backup, recovery and migrations become simpler.
6. Redis remains dedicated to low-latency and ephemeral operations.
7. The application retains the option to introduce a separate message store later.

This is not a claim that PostgreSQL is universally better than MongoDB.

It is a decision that PostgreSQL better matches the current application's data relationships, consistency requirements and operational scale.

---

# 8. Target PostgreSQL Schema

We want a unified message table supporting both DMs and groups.

Conceptual schema:

```sql
CREATE TABLE messages (
    id UUID PRIMARY KEY,

    dm_id UUID REFERENCES direct_messages(id),
    group_id UUID REFERENCES groups(id),

    sender_id UUID NOT NULL REFERENCES users(id),

    content TEXT NOT NULL,

    client_msg_id TEXT,
    request_hash TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT message_parent_check CHECK (
        (dm_id IS NOT NULL AND group_id IS NULL)
        OR
        (dm_id IS NULL AND group_id IS NOT NULL)
    )
);
```

The exact foreign-key names and types must match the existing schema.

### Indexes

DM history:

```sql
CREATE INDEX messages_dm_history_idx
ON messages (dm_id, created_at DESC, id DESC)
WHERE dm_id IS NOT NULL;
```

Group history:

```sql
CREATE INDEX messages_group_history_idx
ON messages (group_id, created_at DESC, id DESC)
WHERE group_id IS NOT NULL;
```

Idempotency:

```sql
CREATE UNIQUE INDEX messages_sender_client_msg_unique
ON messages (sender_id, client_msg_id)
WHERE client_msg_id IS NOT NULL;
```

### Deterministic cursor pagination

Messages are ordered by:

```sql
ORDER BY created_at DESC, id DESC
```

The ID breaks ties when multiple messages share the same timestamp.

For retrieving older messages:

```sql
WHERE
    dm_id = $1
    AND (
        created_at < $2
        OR (created_at = $2 AND id < $3)
    )
ORDER BY created_at DESC, id DESC
LIMIT $4;
```

This is keyset pagination.

It avoids the increasing scan costs and instability associated with large OFFSET values.

---

# 9. Future Reliability Improvements

Returning to PostgreSQL does not mean abandoning the consistency problems we discovered.

Instead, we can solve them with a simpler architecture.

## 9.1 Transactional message creation

A single transaction should ideally:

1. Insert the message.
2. Update the DM/group latest-message metadata.
3. Insert the outbox event.

If any durable operation fails, the transaction rolls back.

## 9.2 Transactional outbox

A background worker publishes committed events to Redis.

The worker should support:

- Pending event retrieval.
- Retry with backoff.
- Duplicate-safe processing.
- Publication status tracking.
- Recovery after process restarts.

Redis Pub/Sub remains a delivery mechanism, not the permanent record.

## 9.3 Reconciliation

Background jobs can detect:

- Stuck outbox events.
- Inconsistent conversation metadata.
- Failed publication attempts.
- Unexpected data inconsistencies.

## 9.4 Independent scaling when necessary

If PostgreSQL eventually becomes a measured bottleneck, we can investigate:

- Read replicas.
- Partitioning.
- Connection pooling.
- Query optimization.
- Archival.
- Dedicated message storage.
- Sharding.

The database choice should evolve with evidence from real workloads.

---

# 10. Architectural Decision Record

## ADR-001: Use PostgreSQL as the sole durable message store

**Status:** Accepted

### Context

We introduced MongoDB for DM and group message persistence while PostgreSQL continued storing relational entities.

This resulted in cross-database consistency requirements for message creation and conversation metadata.

Our current message access patterns are relatively simple and strongly connected to relational entities.

### Decision

Use PostgreSQL for all durable chat data, including messages.

Keep Redis for ephemeral state and real-time event distribution.

### Alternatives considered

**Option A: PostgreSQL only**

Advantages:
- ACID transactions across related data.
- Simpler operational architecture.
- Native relational constraints.
- Easier idempotency enforcement.
- Simpler backup and recovery.

Disadvantages:
- Message storage shares database resources with other application data.
- Less natural for highly variable document structures.
- Independent message-store scaling is less isolated.

**Option B: PostgreSQL + MongoDB**

Advantages:
- Independent storage workloads.
- Flexible document representation.
- Potentially independent sharding and retention.
- Useful polyglot persistence experience.

Disadvantages:
- Cross-database consistency.
- More operational complexity.
- Additional recovery and reconciliation mechanisms.
- No demonstrated performance or scaling benefit for current requirements.

### Consequences

- MongoDB dependencies and infrastructure are removed.
- Message persistence moves to PostgreSQL.
- Existing repository abstractions are retained where practical.
- Message creation and relational metadata updates can share transactions.
- Future storage separation remains possible if workload evidence justifies it.

### Reconsideration conditions

Revisit this decision if:
- Message write throughput becomes a measured PostgreSQL bottleneck.
- Message storage requires independent scaling.
- Retention and archival requirements become substantially different.
- The message model develops requirements better served by a document database.

---

# 11. Interview Narrative

## Short version

"I initially built the chat backend with PostgreSQL and Redis. Later, I explored polyglot persistence by moving message storage to MongoDB while keeping relational entities in PostgreSQL.

The idea was to separate an append-heavy messaging workload and potentially scale it independently.

However, after implementing the integration, I realized the main complexity wasn't message storage itself. It was consistency across two databases.

For example, inserting a message into MongoDB and updating the conversation's latest-message metadata in PostgreSQL could not be done in one ordinary ACID transaction. That introduced partial-failure scenarios and required additional recovery mechanisms.

I evaluated our actual access patterns: chronological message retrieval, keyset pagination, idempotent creation and relational membership authorization. PostgreSQL could handle these requirements without introducing a second durable store.

So I decided to return to PostgreSQL-only persistence and focus on stronger transaction boundaries, database-enforced idempotency and eventually the transactional outbox pattern.

The main lesson was that database separation should solve a demonstrated scaling or data-model problem, not simply create architectural sophistication."

## Likely interviewer follow-up questions

**Q1. Why did you initially choose MongoDB?**

Because messages are relatively self-contained documents with append-heavy writes and chronological retrieval patterns. I wanted to explore independent message storage and scaling.

**Q2. Is MongoDB bad for chat applications?**

No. MongoDB can be an excellent choice for messaging systems. The decision depends on data relationships, workload, consistency requirements and operational constraints.

**Q3. Why is using two databases harder?**

Because PostgreSQL and MongoDB do not share an ordinary ACID transaction. A business operation spanning both can partially succeed, requiring retries, reconciliation or distributed transaction patterns.

**Q4. Could you have solved the consistency problem while retaining MongoDB?**

Yes. We could use idempotent operations, a saga or reconciliation workers. We could also introduce an outbox for event delivery. But that complexity wasn't justified by our current workload.

**Q5. Can PostgreSQL handle high-volume chat messages?**

Yes, depending on workload and architecture. Indexing, keyset pagination, partitioning, connection pooling, replicas and eventually sharding can address different scaling bottlenecks. The actual decision should be benchmark-driven.

**Q6. What did you learn from this exploration?**

A technology can be technically suitable but architecturally unnecessary. Database selection must account for consistency boundaries and operational cost, not only the database's individual capabilities.

**Q7. What would make you choose MongoDB again?**

A demonstrated requirement for independent message-store scaling, flexible document structures, or separate retention and archival behavior.

**Q8. What would you improve next?**

Transactional outbox for reliable event publication, robust retry handling, delivery acknowledgements and reconciliation.

---

# 12. Important Honesty and Evidence Notes

This document records the architectural reasoning and intended final design.

Do not claim that every proposed reliability feature has already been implemented.

In particular, distinguish:

- Implemented MongoDB persistence from the intermediate architecture.
- Implemented PostgreSQL persistence from the final migration.
- Existing idempotency from any planned improvements.
- Existing Redis Pub/Sub from a transactional outbox.
- Tested behavior from proposed behavior.

Before using this narrative in an interview, verify the final code and migration history.

The strongest version of this story is not "I tried MongoDB and PostgreSQL was better."

It is:

"I explored a separate persistence layer, identified the consistency boundaries it introduced, evaluated those costs against the actual workload, and simplified the architecture while retaining the ability to scale independently in the future."

---

# 13. Final Takeaway

The architectural evolution was:

**PostgreSQL + Redis**

→ Explore independent message persistence.

**PostgreSQL + MongoDB + Redis**

→ Discover cross-database consistency and operational costs.

**PostgreSQL + Redis**

→ Return to a single durable source of truth, with a clearer path toward transactional reliability.

The goal was not to minimize the number of technologies.

The goal was to minimize unnecessary complexity while preserving correctness and future scalability.


###
I initially built message persistence using PostgreSQL and Redis. Later, I explored polyglot persistence by introducing MongoDB specifically for DM and group messages while keeping relational entities in PostgreSQL.

The motivation was to separate an append-heavy messaging workload and explore independent scaling.

However, this introduced cross-database consistency problems. A message could be successfully inserted into MongoDB while updating the conversation's latest-message metadata in PostgreSQL failed.

After evaluating our actual workload, I realized that our message operations were strongly connected to relational entities and required chronological retrieval, cursor pagination, idempotency and atomic metadata updates.

I decided to consolidate durable message storage back into PostgreSQL.

During the migration, I implemented a PostgreSQL repository behind the existing domain interface. Message insertion and conversation/group metadata updates now execute inside a single transaction.

I also implemented database-enforced idempotency using a partial unique index on sender ID and client message ID. Duplicate requests retrieve the original message and compare a SHA-256 request hash to distinguish legitimate retries from conflicting reuse of an idempotency key.

Redis Pub/Sub publishing happens only after the transaction commits.

The migration also retained deterministic keyset pagination using `(created_at, id)` ordering and removed MongoDB dependencies and infrastructure.

The main lesson was that database separation should be driven by demonstrated workload requirements. In our case, simplifying the consistency boundary was more valuable than maintaining a separate message database.