# Relay — Master Project Specification and Engineering Roadmap

**Project:** Relay  
**Repository:** https://github.com/shraj19/chat  
**Primary language:** Go  
**Project category:** Anonymous communication, privacy engineering, distributed systems, applied AI, and backend systems research  
**Document purpose:** Define the end-state vision, engineering principles, architecture progression, implementation roadmap, evaluation criteria, and operating instructions for an AI coding agent.

---

# 1. Executive Summary

Relay is intended to evolve from a conventional real-time chat application into a practical, privacy-focused communication platform and a reproducible engineering research project.

It combines five areas:

1. **Anonymous communication:** Allow people to discover and communicate with compatible strangers without unnecessarily exposing their real-world identities.
2. **Interest-based matching:** Match users according to shared interests, preferences, compatibility, and availability.
3. **Secure messaging:** Protect message contents using established end-to-end encryption protocols and appropriate key-management practices.
4. **Privacy engineering:** Investigate how to reduce the information visible to servers and network observers.
5. **Systems engineering and applied AI:** Build reliable distributed messaging, evaluate semantic matching, and measure performance, privacy, security, and infrastructure trade-offs.

Relay must be both a usable application and an experimental platform.

The product should work correctly under normal conditions. The research platform should make it possible to compare alternative designs using reproducible tests, explicit threat models, and measured results.

The project must not become a disconnected collection of features added merely to increase the technology list on a résumé.

# 2. End-State Vision

At maturity, Relay should support the following capabilities.

## 2.1 User-facing product

Users should be able to:

- Create a pseudonymous account or session without making their real-world identity central to the experience.
- Select interests, preferences, and conversation topics.
- Find compatible people through mutual matching.
- Start anonymous conversations without automatically revealing their profiles.
- Exchange messages in real time.
- Resume conversations after temporary disconnections, subject to the chosen message-retention policy.
- End a conversation and optionally match again.
- Block users, report abuse, and control their discoverability.
- Verify communication keys where appropriate.
- Communicate using end-to-end encrypted messaging.
- Reveal selected identity information only through an explicit, mutually agreed mechanism, if that feature is retained.
- Understand the privacy limitations of the system rather than receiving misleading promises of complete anonymity.

## 2.2 Engineering end state

The backend should demonstrate:

- Correct concurrent matchmaking.
- Explicit consistency and message-delivery semantics.
- Secure authentication and authorization.
- Reliable WebSocket lifecycle management.
- Idempotent operations and recovery from retries.
- Multi-instance communication and coordination.
- Appropriate persistence and cache consistency.
- End-to-end encryption using established protocols and libraries.
- Structured logging, metrics, tracing, and failure diagnostics.
- Load testing, concurrency testing, fault injection, and reproducible benchmarks.
- Clearly defined operational limits and tested failure behavior.

## 2.3 Research end state

Relay should support controlled experiments that answer questions such as:

- What information can a curious server infer about users and their relationships?
- Which information must the server know to provide matching and messaging?
- How much can server-visible metadata be reduced without making the product impractical?
- What latency, bandwidth, storage, and computational costs are introduced by privacy protections?
- How does semantic matching compare with keyword matching?
- How does matching quality change when the system has less access to user information?
- How do delivery guarantees and recovery mechanisms affect latency and resource consumption?
- Which privacy improvements are meaningful under a precisely defined attacker model?

The project should eventually produce reproducible experiment reports, architecture diagrams, threat models, benchmark datasets where appropriate, and documented conclusions.

# 3. Core Research Question

The central research question is:

**How much privacy can a practical communication and interest-matching system provide, and what functionality, performance, security, and infrastructure costs arise as server-observable information is progressively minimized?**

Investigate this question across several dimensions:

- Content confidentiality
- Identity privacy
- Relationship and social-graph privacy
- IP-address exposure
- Metadata privacy
- Unlinkability between sessions or activities
- Forward secrecy
- Abuse resistance
- Matching quality
- Reliability and availability

Do not treat these properties as interchangeable. End-to-end encryption, for example, protects message contents but does not automatically hide participants, IP addresses, message timing, message sizes, or communication relationships.

# 4. Project Principles

Every implementation and architectural decision must follow these principles.

## 4.1 Correctness before complexity

Establish that existing behavior works before adding major capabilities.

Do not build advanced privacy mechanisms on top of untested messaging, broken authorization, or unreliable delivery.

## 4.2 Measurable engineering

Every significant optimization or research feature must have:

- A stated hypothesis.
- A baseline.
- A reproducible experiment.
- Relevant metrics.
- Known limitations.
- A conclusion supported by observed evidence.

Never invent benchmark numbers or claim production-scale capability based only on simulated load.

## 4.3 Privacy by design

Collect and retain only information required by the product and its explicitly chosen operational policies.

Document why every sensitive field is collected, where it is stored, which components can access it, and when it is deleted.

## 4.4 Standard cryptography

Never invent cryptographic primitives or ad hoc encryption protocols.

Use established, maintained implementations and protocols. Document key management, authentication, verification, recovery, and residual metadata exposure.

## 4.5 Simplicity before distributed complexity

Begin with the simplest architecture that satisfies the requirements.

Introduce additional services, queues, databases, relays, and coordination mechanisms only when a specific requirement or experiment justifies them.

## 4.6 AI-assisted development with human ownership

AI coding agents may implement bounded tasks, generate tests, analyze failures, and review code.

The project owner remains responsible for architecture, threat models, correctness requirements, security decisions, and acceptance of changes.

The agent must not make large, unreviewed architectural changes simply because they are easy to generate.

# 5. Existing System: Treat as an Unknown Baseline Until Audited

The existing repository is believed to contain a Go-based real-time chat application using components such as:

- Go and Fiber
- WebSockets
- PostgreSQL
- Redis
- JWT-based authentication
- Real-time message distribution
- Presence tracking
- Idempotency and authorization checks
- Metrics and local observability infrastructure

These are starting assumptions, not proof of the current implementation's correctness or completeness.

**The first task is to inspect the actual repository and verify every assumption against the current code.**

Do not rewrite the project from scratch merely because a different architecture looks cleaner.

Produce a baseline audit covering:

1. Repository structure and package responsibilities.
2. Application startup and shutdown.
3. HTTP routes and middleware.
4. Authentication and authorization boundaries.
5. WebSocket connection lifecycle.
6. Message persistence and delivery flow.
7. Redis usage and failure behavior.
8. PostgreSQL schema, migrations, and transaction boundaries.
9. Idempotency implementation and its concurrency guarantees.
10. Presence tracking and expiration behavior.
11. Rate limiting and abuse controls.
12. Existing tests and untested critical paths.
13. Logging, metrics, tracing, and deployment configuration.
14. Secrets management and configuration validation.
15. Known bugs, technical debt, and operational risks.

For every finding, identify the relevant file or symbol, describe the observed behavior, explain the impact, and provide evidence.

Do not claim that a vulnerability exists without demonstrating the vulnerable path or clearly labeling the finding as an unverified risk.

# 6. Target Architecture

The target is a modular system, not necessarily a large collection of microservices.

Logical components may include:

- API and session management
- Authentication and authorization
- WebSocket connection management
- Messaging and delivery
- Conversation and participant management
- Matching and candidate retrieval
- Interest and preference management
- Abuse prevention and moderation
- Cryptographic session management
- Privacy-preserving transport or relay
- Persistence and cache coordination
- Observability and experimentation
- Optional AI inference

These components may initially live in one Go application. Split them into independently deployed services only when justified by isolation, scaling, deployment, or experimental requirements.

A possible logical flow is:

User client → Go API / WebSocket backend → matching or messaging component → persistence and coordination infrastructure.

For AI matching:

User-selected interests → embedding generation → candidate retrieval → ranking and eligibility checks → mutual match coordination.

For encrypted messaging:

Sender client encrypts message → backend transports opaque ciphertext → recipient client decrypts message.

The server may still need routing information and delivery metadata. Explicitly document what remains visible.

# 7. Staged Architecture Evolution

Relay should evolve through controlled stages. Each stage must preserve a working version of the previous capabilities.

## Stage 0 — Audit and establish the baseline

**Goal:** Understand and measure the existing application before changing it.

Tasks:

- Inspect the repository and document the current architecture.
- Run the existing tests and identify failures.
- Add missing unit and integration tests around critical paths.
- Map the message lifecycle from client submission to recipient delivery.
- Verify authentication, participant authorization, and idempotency.
- Test duplicate requests and concurrent operations.
- Test WebSocket disconnections and reconnections.
- Test Redis and PostgreSQL unavailability.
- Verify graceful shutdown and cleanup of active connections.
- Add or repair structured metrics, logging, and tracing.
- Create reproducible baseline benchmarks.

Required outputs:

- Architecture document.
- Data-flow diagram.
- Initial threat model.
- Server-knowledge inventory.
- Test coverage and known-failure report.
- Baseline performance report.
- Prioritized issue list.

Measure applicable values including throughput, P50/P95/P99 latency, CPU, memory, database load, Redis load, bytes transferred, and failure-recovery behavior.

Do not advance merely because the application starts successfully. Advance when critical behavior has explicit tests and the baseline is documented.

## Stage 1 — Reliable messaging foundation

**Goal:** Make ordinary messaging reliable and understandable before introducing advanced privacy mechanisms.

Tasks:

- Define the semantics of message acceptance, persistence, delivery, acknowledgement, and retry.
- Define what happens when the database write succeeds but downstream publication fails.
- Investigate transactional-outbox or equivalent designs where needed.
- Define duplicate handling and idempotency guarantees.
- Establish reconnect behavior and history synchronization.
- Define message ordering guarantees and their scope.
- Test multiple application instances.
- Verify cache invalidation and participant authorization.
- Handle expired sessions and disconnected clients safely.
- Add meaningful failure-injection tests.

Do not claim exactly-once delivery unless the end-to-end semantics justify that claim. Distinguish database persistence, at-least-once delivery, duplicate suppression, and client acknowledgement.

Deliverable: a documented, tested messaging subsystem with explicit guarantees and known limitations.

## Stage 2 — Anonymous interest matching

**Goal:** Turn Relay into a product that provides a reason to use it beyond ordinary chat.

Required features:

- User-selected interests and preferences.
- Pseudonymous identities.
- Matchmaking queues.
- Mutual compatibility rules.
- Atomic match creation.
- Prevention of one user being assigned to conflicting active matches.
- Handling of cancellation, timeouts, stale queue entries, and disconnected users.
- Conversation creation after a successful match.
- Block and report functionality.
- Abuse prevention and rate limits.
- Appropriate retention and deletion policies.

Begin with a deterministic matching baseline, such as weighted interest overlap with hard eligibility constraints.

Do not begin with an elaborate AI model. First determine whether the basic matching process is correct and useful.

Measure:

- Time to find a match.
- Match acceptance rate.
- Conversation continuation rate.
- Distribution of matches across users.
- Repeated-match frequency.
- Queue wait-time distribution.
- Computational cost.
- Match quality based on explicit relevance judgments or consent-based feedback.

Define fairness precisely. Avoid using a single vague fairness score.

Deliverable: a usable anonymous matching product with reproducible matching evaluations.

## Stage 3 — Semantic matching and applied AI

**Goal:** Determine whether AI improves the quality of interest-based matching enough to justify its complexity and cost.

### Baseline

Represent interests using structured categories, tags, and deterministic scoring.

### AI implementation

- Generate semantic embeddings from user-selected interests or short, explicitly provided preference descriptions.
- Evaluate a suitable embedding model.
- Store or retrieve vectors using PostgreSQL with pgvector or another justified index.
- Retrieve candidate users through semantic similarity.
- Apply eligibility constraints and mutual preferences.
- Optionally rerank candidates using a separate ranking function.
- Keep final match creation under the backend's concurrency and authorization controls.

AI similarity must never bypass blocking, eligibility, consent, or authorization.

### Evaluation

Compare the deterministic baseline with semantic matching.

Use appropriate ranking metrics, such as Precision@K and NDCG, when a labeled relevance dataset is available. Also measure actual acceptance and conversation continuation separately.

Record:

- Model and version.
- Dataset and evaluation protocol.
- Ranking quality.
- Inference latency.
- End-to-end matching latency.
- CPU and memory consumption.
- Cache hit rate.
- Model-serving cost.
- Performance when the model is unavailable.
- Sensitive information that embeddings or input descriptions may reveal.

Start with a pretrained embedding model. Do not train a foundation model from scratch.

Keep the core backend in Go. Use Python for model experimentation or inference if it provides a meaningful advantage, rather than introducing a separate service by default.

### Optional AI-assisted abuse prevention

After the basic safety system works, evaluate text classification or behavioral signals for spam and abuse detection.

Use model predictions as signals for appropriate interventions, not as unquestionable proof of misconduct. Evaluate precision, recall, false positives, latency, and cost.

Do not send private conversation contents to external AI services by default. Any processing of sensitive content must be justified by the privacy model and clearly disclosed.

Deliverable: a measured comparison of rule-based and AI-assisted matching, with a clear decision about whether the AI component is worth retaining.

## Stage 4 — End-to-end encryption

**Goal:** Ensure that the service backend does not need access to plaintext message contents.

Tasks:

- Define the adversary and security goals.
- Select a suitable established protocol or maintained implementation.
- Design client-side identity and session-key management.
- Implement authenticated key establishment.
- Define key verification and protection against man-in-the-middle attacks.
- Implement authenticated encryption using a supported library.
- Handle nonce requirements and key lifecycles correctly.
- Evaluate forward secrecy and post-compromise security requirements.
- Define how reconnects and multi-device support affect the protocol.
- Decide how encrypted message history, backups, and account recovery should work.
- Document what the server can still observe.

Do not invent a custom protocol from individual cryptographic primitives.

Do not label the system end-to-end encrypted merely because it encrypts messages before writing them to PostgreSQL. The recipient must be able to authenticate the sender and decrypt the message, while the server must not possess the keys required to decrypt it.

Begin with a narrowly scoped, documented security model. Multi-device messaging, group encryption, and sophisticated ratcheting can follow only when the initial design is understood and tested.

Test:

- Tampered ciphertext.
- Invalid authentication tags.
- Replayed messages.
- Key changes.
- Unverified identities.
- Lost or expired keys.
- Reconnects and session restoration.
- Compatibility and migration between protocol versions.

Deliverable: a documented E2EE implementation using established cryptographic components, with explicit security assumptions and limitations.

## Stage 5 — Metadata minimization

**Goal:** Reduce unnecessary server knowledge beyond message-content confidentiality.

Create a server-knowledge inventory for every architecture.

Examples of potentially visible information include:

- Account or pseudonymous identifiers.
- Source IP addresses.
- Conversation participants.
- Message timestamps and sizes.
- Message routing destinations.
- Interest vectors or selected interests.
- Match candidates and outcomes.
- Presence and availability.
- Connection frequency and duration.
- Abuse reports and enforcement decisions.

For each item, answer:

1. Which component can observe it?
2. Why does that component need it?
3. How long is it retained?
4. Can it be removed, coarsened, or derived client-side?
5. What functionality breaks if it is hidden?
6. What is the cost of the proposed mitigation?

Potential experiments:

- Reduce retained message and connection metadata.
- Use short-lived pseudonymous identifiers where appropriate.
- Minimize logging of sensitive fields.
- Reduce the linkability of matching and messaging records.
- Compare different retention policies.
- Evaluate client-side versus server-side interest processing.

Do not assume that pseudonyms, hashing, or deleting usernames automatically anonymizes data. Stable identifiers and behavioral patterns can still enable linkage.

Deliverable: a comparison of server-visible information before and after each mitigation.

## Stage 6 — IP privacy and relay architecture

**Goal:** Investigate whether a relay can reduce exposure of users' network addresses to communication peers.

Start with a precise threat model:

- Is the threat a peer learning another user's IP?
- Is the threat the application server learning it?
- Is the threat a network observer linking communication endpoints?
- Is the threat a compromised relay?

These are different problems.

Design the smallest relay architecture that addresses the selected threat. Test authentication, routing authorization, abuse prevention, capacity, failure recovery, and logging behavior.

Measure:

- Additional network hops.
- P50/P95/P99 message latency.
- Bandwidth overhead.
- Relay CPU and memory.
- Availability and recovery.
- Which IP addresses are visible to each component.

A relay does not inherently hide an IP address from every server or network observer. State exactly which observer is prevented from seeing which information.

Deliverable: a documented IP-exposure comparison and an experimental relay implementation if justified.

## Stage 7 — Privacy-preserving matching

**Goal:** Investigate whether matching can be performed with less information exposed to the central server.

Potential directions:

- Client-side matching.
- Private set intersection for suitable matching formulations.
- Oblivious pseudorandom-function-based protocols.
- Secure computation for narrowly defined operations.
- Private candidate retrieval.
- Privacy-preserving embeddings or similarity evaluation, where technically justified.

Do not implement all of these approaches. Select one concrete question and compare it with the ordinary server-side baseline.

For example:

Can a protocol match users with overlapping interests while preventing the server from directly observing their full interest sets?

Measure:

- Matching quality.
- Protocol correctness.
- Communication rounds.
- Bytes transferred.
- Computation and memory.
- End-to-end latency.
- Failure behavior.
- Leakage under the defined adversary model.

Privacy guarantees must come from the actual protocol and its assumptions, not from the presence of encryption alone.

Deliverable: one well-defined, reproducible comparison of conventional matching and a privacy-preserving alternative.

## Stage 8 — Traffic-analysis resistance

**Goal:** Evaluate whether timing and message-size patterns allow an observer to infer communication behavior even when message contents are encrypted.

Possible techniques:

- Message padding.
- Fixed-size or size-bucketed messages.
- Batching.
- Delayed delivery.
- Cover traffic.
- More uniform communication schedules.

These mechanisms can increase latency, bandwidth, energy use, and infrastructure costs substantially.

Begin with a baseline attack or inference experiment. Establish what an observer can infer before applying mitigations.

Then measure the reduction in inference accuracy and the cost of each mitigation.

Do not claim resistance to traffic analysis without defining the observer, available data, attack method, and evaluation metric.

Deliverable: a controlled experiment documenting privacy improvement and practical cost.

## Stage 9 — Distributed reliability and scaling

**Goal:** Test whether the system continues to behave correctly as load increases and components fail.

Areas to investigate:

- Multiple Go application instances.
- Shared session and presence state.
- Matchmaking coordination across instances.
- Duplicate and reordered events.
- Persistent delivery and reconnect recovery.
- Backpressure and slow consumers.
- Redis failure and recovery.
- Database failure and recovery.
- Connection churn.
- Graceful shutdown.
- Resource exhaustion.
- Rate limiting under distributed load.

Choose mechanisms based on the consistency and delivery requirements. Do not add Kafka, Raft, Kubernetes, or additional databases merely to increase architectural complexity.

Simulate increasing user counts and clearly distinguish simulated capacity from demonstrated production capacity.

Deliverable: repeatable load and fault-injection reports with documented operating limits.

# 8. Research and Experimentation Framework

Every major architectural change must have a corresponding experiment.

Use a consistent record:

- Experiment ID.
- Research question.
- Hypothesis.
- Baseline architecture.
- Modified architecture.
- Threat model.
- Hardware and deployment configuration.
- Dataset and workload.
- Number of trials.
- Metrics and measurement method.
- Results.
- Variance or uncertainty.
- Limitations.
- Conclusion.
- Reproduction instructions.

Examples of metrics:

**Performance**
- P50, P95, and P99 latency.
- Throughput.
- CPU and memory.
- Database query latency.
- Bytes per message.
- Network bandwidth.
- Resource cost per operation.

**Reliability**
- Lost messages.
- Duplicate messages.
- Ordering violations.
- Recovery time.
- Failure rate.
- Reconnect success rate.

**Matching**
- Precision@K.
- NDCG.
- Match acceptance rate.
- Conversation continuation.
- Queue waiting time.
- Match distribution and repeated-match rate.

**Privacy**
- Server-visible fields.
- Retained metadata.
- Linkability across sessions.
- Identity or relationship inference accuracy.
- Success of defined attacks.
- Additional communication and computation cost.

Do not use one metric to represent all dimensions of system quality.

Store benchmark scripts, configuration, raw results, and analysis together. Clearly label synthetic data and simulated workloads.

# 9. Testing Requirements

The project must use multiple levels of testing.

## Unit tests

Test deterministic business logic, validation, serialization, state transitions, and matching scores.

## Integration tests

Test real interactions with PostgreSQL, Redis, WebSockets, and other infrastructure components using controlled environments.

## Concurrency tests

Test simultaneous matching requests, duplicate submissions, connection cleanup, concurrent message delivery, and shared-state mutation.

Use Go's race detector where applicable. Passing the race detector does not prove logical correctness.

## Failure tests

Test dependency timeouts, dropped connections, process restarts, partial failures, retry storms, and malformed input.

## Security tests

Test authorization bypass attempts, invalid tokens, replay behavior, injection risks, rate-limit bypasses, sensitive logging, and the relevant protocol-specific attack cases.

## Performance tests

Use repeatable workloads, warm-up where appropriate, multiple trials, and comparable environments.

Every bug discovered should ideally become a regression test.

# 10. Repository Organization

Do not reorganize the repository before understanding its existing structure.

A possible future structure is:

    cmd/
      server/
      benchmark/
      experiment/

    internal/
      auth/
      sessions/
      messaging/
      delivery/
      matching/
      presence/
      moderation/
      storage/
      transport/
      observability/

    crypto/
    relay/
    ai/
    experiments/
      matching/
      privacy/
      performance/
      reliability/

    migrations/
    tests/
      integration/
      concurrency/
      security/
      load/

    docs/
      architecture/
      threat-model/
      decisions/
      experiments/
      operations/

    benchmarks/
      workloads/
      results/

Keep the structure aligned with actual package responsibilities. Do not create empty packages or directories merely to match this example.

# 11. AI Coding Agent Operating Instructions

These instructions are mandatory for any agent implementing Relay.

## Rule 1 — Inspect before modifying

Read the relevant source code, tests, configuration, and documentation before proposing a change.

Trace the existing execution path. Do not infer implementation behavior from the README alone.

## Rule 2 — Maintain a living plan

Maintain or update appropriate project documents, such as:

- `docs/PROJECT_PLAN.md`
- `docs/ARCHITECTURE.md`
- `docs/THREAT_MODEL.md`
- `docs/ROADMAP.md`
- `docs/decisions/`
- `docs/experiments/`

Reuse existing documentation when suitable. Avoid creating redundant files.

Record decisions, unresolved questions, risks, and dependencies between tasks.

## Rule 3 — Work in bounded milestones

Do not attempt to implement the entire roadmap in one task.

For each milestone:

1. Inspect.
2. State the current behavior.
3. Identify the exact gap.
4. Propose the smallest adequate change.
5. Identify affected interfaces and data.
6. Define acceptance criteria.
7. Implement.
8. Add tests.
9. Run relevant verification.
10. Review the diff.
11. Document results and remaining risks.

## Rule 4 — Preserve existing behavior

Avoid breaking API contracts, database compatibility, authentication behavior, and existing features without explicit justification.

Use migrations and backward-compatible transitions when necessary.

Never remove existing behavior simply to make tests pass.

## Rule 5 — Do not fabricate verification

Never claim tests, benchmarks, builds, security audits, or deployments succeeded unless they were actually run and the results were observed.

If an environment limitation prevents verification, state exactly what was not tested.

## Rule 6 — Review generated code critically

Inspect:

- Error handling.
- Resource cleanup.
- Goroutine lifecycle.
- Locking and atomicity.
- Database transactions.
- Redis consistency.
- Input validation.
- Authorization.
- Timeouts and cancellation.
- Retry behavior.
- Logging of sensitive data.
- Configuration and secrets.
- Performance under contention.

Generated tests can share the implementation's incorrect assumptions. Add independent tests for important invariants.

## Rule 7 — Protect cryptographic boundaries

Never introduce custom encryption protocols, homemade key exchange, insecure random generation, hardcoded keys, or unreviewed cryptographic shortcuts.

Treat cryptographic changes as high-risk design decisions requiring explicit review.

## Rule 8 — Keep architecture proportional to requirements

Do not add a microservice, queue, database, cache, orchestration platform, or external AI dependency without stating what problem it solves.

Prefer the smallest design that meets the acceptance criteria.

## Rule 9 — Do not expand scope silently

If implementation exposes a major architectural issue, document it and propose a separate task. Do not combine unrelated rewrites with the requested feature.

## Rule 10 — Report every milestone

At the end of each milestone, report:

- What changed.
- Why it changed.
- Files modified.
- Tests added.
- Commands and tests actually run.
- Results and failures.
- Security or correctness implications.
- Performance changes, if measured.
- Remaining limitations.
- Recommended next milestone.

# 12. Explicit Non-Goals

Unless a specific requirement justifies them, do not prioritize:

- Building a generic chatbot.
- Adding AI-generated conversation starters merely for novelty.
- Voice and video calls before the messaging foundation is reliable.
- Social feeds, likes, stories, or unrelated engagement features.
- Training a foundation model from scratch.
- Implementing cryptographic primitives from scratch.
- Adding Kubernetes or microservices solely for résumé keywords.
- Claiming millions of real users are supported because a load generator simulated that number.
- Adding advanced privacy mechanisms without an explicit threat model.
- Building several matching algorithms without evaluating them against a common baseline.

# 13. Definition of Done

A feature is not complete merely because its main happy path works.

For each feature, completion requires:

- Requirements and acceptance criteria documented.
- Relevant code implemented.
- Tests for expected and invalid behavior.
- Concurrency and failure behavior addressed where relevant.
- Authorization and privacy implications reviewed.
- Relevant tests executed.
- Known limitations documented.
- Observability added where appropriate.
- Documentation updated.
- Changes reviewed for scope and unnecessary complexity.

For research features, also require a reproducible experiment and a report containing actual results.

# 14. Final Deliverables

At maturity, Relay should have:

1. A usable anonymous interest-matching application.
2. A reliable and tested Go messaging backend.
3. A documented and appropriately implemented E2EE design.
4. A clear threat model and server-knowledge inventory.
5. At least one measured semantic-matching evaluation.
6. At least one reproducible privacy-preserving matching or metadata-reduction experiment.
7. Documented IP-exposure and traffic-analysis limitations, with experiments where justified.
8. Repeatable performance and reliability benchmarks.
9. Integration, concurrency, security, and failure tests.
10. Architecture decision records and deployment documentation.
11. Research reports that explain both improvements and trade-offs.

These are intended outcomes, not claims about what the repository currently supports.

# 15. Execution Plan

## Core Product Scope (Committed)

The following milestones define the **shippable product**:

**Milestone A:** Audit the existing repository and establish the actual baseline.

**Milestone B:** Fix critical correctness and security issues; add tests for messaging, authorization, idempotency, concurrency, and dependency failures.

**Milestone C:** Instrument the system and establish reproducible performance and reliability benchmarks.

**Milestone D:** Implement anonymous mutual interest matching with deterministic rules and robust concurrency handling.

**Milestone E:** Evaluate matching quality and introduce semantic embeddings only when a baseline and evaluation method exist.

**Milestone F:** Define and implement E2EE using an established protocol or maintained implementation.

**After Milestone F, Relay is a complete, differentiated product** — not a generic chat app, but an anonymous interest-matching platform with end-to-end encryption.

## Future Research (Not Committed)

The following are **potential future directions**, not part of the core product plan. Pursue only if time, interest, and learning goals justify them:

- **Stage 5:** Metadata minimization and server-knowledge inventory
- **Stage 6:** IP privacy and relay architecture  
- **Stage 7:** Privacy-preserving matching (PSI, secure computation)
- **Stage 8:** Traffic-analysis resistance
- **Stage 9:** Distributed reliability at scale

These represent fascinating research problems but are beyond what's needed for a usable, interview-ready product. Document them as "future work" in any presentation or README.

Do not skip earlier milestones because later ones appear more impressive.

# 16. First Task for the Agent

Do not immediately implement a new feature.

Start by auditing the current repository.

Return a report with these sections:

1. **Current architecture:** What exists, with source-file references.
2. **Verified functionality:** What works according to code and tests.
3. **Critical correctness risks:** Race conditions, consistency problems, delivery gaps, lifecycle issues, and failure behavior.
4. **Security and privacy audit:** Authentication, authorization, sensitive data, logging, key management, and metadata exposure.
5. **Testing gaps:** Which important behaviors are untested.
6. **Performance baseline:** Existing measurements and how to reproduce them; clearly mark unavailable measurements.
7. **Architecture discrepancies:** Differences between documentation and actual implementation.
8. **Prioritized remediation plan:** Ordered tasks with impact, dependencies, and acceptance criteria.
9. **Proposed first implementation milestone:** One bounded change with tests and a verification plan.

Do not perform a broad rewrite during this audit. Separate verified defects from hypotheses, and distinguish observed evidence from recommendations.

**The overall objective is to turn Relay into a working, secure, measurable, and research-grade privacy-focused communication system—not merely a large codebase.**
