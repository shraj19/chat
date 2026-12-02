[33m0830b40[m[33m ([m[1;36mHEAD[m[33m -> [m[1;32mmain[m[33m)[m fix: handler tests now create real database users before testing
[33m32cfeea[m feat: add comprehensive handler tests for dm, group, friend packages
[33m5706217[m Delete internal/conversation package — migration complete
[33md8b17b8[m Batch 5 Refactor: Complete migration from conversation to dm/group/friend
[33m65f78a8[m Batch 4 Cleanup: Fix API contract mismatches and remove duplicate request structs
[33mb7ad464[m[33m ([m[1;31morigin/main[m[33m, [m[1;31morigin/HEAD[m[33m)[m Batch 3 Refactor: Add DTOs for friend, group, dm packages with enum conversion
[33m0d8f47a[m Merge pull request #8 from shraj19/conversaiton-refactor
[33m048f89c[m[33m ([m[1;31morigin/conversaiton-refactor[m[33m, [m[1;32mconversaiton-refactor[m[33m)[m chore(user): removed redundant method check. Improved responses and made explicit response schema
[33m96add71[m chore(server): wire friend reject route, unified message service, and realtime handler
[33m8baef7e[m feat(message,realtime): unify DM/group message delivery with MongoDB and Redis Pub/Sub
[33m78debca[m feat(auth): add MustUserID request helper
[33m05194f0[m feat(group,dm): support public/private group join and unify cursor pagination
[33mf51744e[m feat(friend): enforce recipient authorization and add reject request endpoint
[33m3da5bdf[m feat(web): wire DM, group, friend APIs and WebSocket client
[33m12cf866[m feat: wire friend routes, add group messages route, expand friend repo tests
[33m315d380[m feat: wire dm/group/friend repos, handlers, and routes in main
[33md8d0dc9[m feat: add friend repository
[33m957f227[m feat: add group repository and handler
[33mabb8e08[m feat: add dm repository and handler
[33m9bde2bd[m go: update go.sum after mgm dependency changes
[33m070aa6c[m dm: add repository for DirectConversation
[33me927b32[m directconversation: rename type→chat_type, unique index on (user1_id, user2_id, chat_type)
[33ma191c3f[m feat(user): add profile updates with visibility validation
[33ma90bfae[m feat(frontend/chat): add modular chat layout components and ChatPage shell
[33m772c93a[m test(backend): add MongoDB local compose, testcontainers/env overrides, and message test scaffolding
[33mda9d2d9[m feat(backend/mongo): add MongoDB message repository, cursor pagination, and wiring
[33m8d32464[m feat(backend/schema): add Ent schemas for DMs, groups, friends, and user profiles
[33m49de0d5[m docs: add architecture, product specs, roadmaps, and November dev log
[33m951a55f[m refactor: extract interfaces for SOLID compliance and testability
[33m2deb585[m feat(web): add profile page, dynamic navbar, error handler, auth redirects
[33md838e9b[m feat(web): add auth flow with login, register, protected routes
[33mda49fde[m feat(web): add auth pages, routing, and Zod validation
[33mfea2e8e[m feat: add React frontend to create monorepo structure
[33m44f6c07[m feat(logging): enrich participant cache logs with context
[33m2cb240b[m feat(observability): add Loki + Promtail for log aggregation
[33me0db6f3[m feat(logging): enrich handler logs with request_id and context
[33m3e6f84e[m docs(conversation): clarify race-condition handling in Create
[33mabbedbd[m feat(logging): enrich participant cache error log with context
[33m5a738fa[m feat(logging): enrich user handler logs with request_id and context
[33m023a1bd[m feat(realtime): add session ID and lifecycle logging for WebSocket connections
[33m013be8f[m feat(middleware): add request ID middleware for log correlation
[33m78a9076[m docs: update README with metrics, observability, and current structure
[33mc1035eb[m[33m ([m[1;32mprometheus-add[m[33m)[m chore: add local dev stack (Postgres, Redis, Prometheus, Grafana)
[33m48b3dc9[m refactor(routes): use Go 1.22+ method patterns for proper r.Pattern labels
[33m78a2b3d[m feat(metrics): instrument conversation and user repositories with DB metrics
[33m98bc32e[m feat(metrics): add DB query instrumentation via ObserveDBQuery helper
[33m27f93c6[m fix(realtime): run idle-client check inside the hub goroutine
[33m7bbfe6b[m feat(metrics): add WebSocket + rate-limit instrumentation, dedupe cache metrics
[33m0faf80f[m feat: refactor HTTP response handling to use httpx package for consistency
[33mc5b4fe3[m refactor: use validator translator for messages, regex for username rule
[33me2960b3[m feat: enhance error handling and improve code documentation across auth, conversation, and realtime packages
[33m6cbf631[m feat: add docing, some naming and import conventional changes
[33mb0f2021[m Merge pull request #7 from Srajan-Sanjay-Saxena/main
[33m89149ed[m Merge remote-tracking branch 'origin/main' into prometheus-add
[33mfc9df1d[m[33m ([m[1;31morigin/prometheus-add[m[33m)[m refactor: namespace participant cache key under cache: prefix
[33m344a0ce[m Merge branch 'shraj19:main' into main
[33mab3335b[m fix: chagned the same site method to lax
[33m6b88db3[m Update run command in README for server path
[33m8236c03[m Update build command to specify server path
[33m9e62e8d[m Merge pull request #6 from shraj19/prometheus-add
[33me7e0cde[m Merge pull request #5 from shraj19/promethus-add
[33m63ccc50[m Merge pull request #4 in prometheus-add
[33m94953d3[m refactor: prettified the code structure
[33maf8d32b[m refactor: reusing the Config struct instead of loading
[33m6f8c913[m feat: instrument cache layer metrics and route all participation checks through cache
[33mdec88a8[m feat: add Prometheus HTTP metrics middleware and /metrics endpoint
[33mc071a96[m feat: define prometheus metrics definitions
[33mea1b84d[m fix X-Forwarded-For spoofing with realclientip-go
[33m3b8889b[m use go-cache for memory cache, singleflight for populate dedup
[33ma786cf0[m replace custom rate limiter with go-redis/redis_rate
[33m6c7a567[m refactor tests to table-driven pattern
[33m6a9fdbf[m add test infra and fix JWT to accept secret as param
[33m459b66c[m merged pr from srajan-sanjay-sxena
[33m58709d7[m Merge commit 'refs/pull/3/head' of github.com:shraj19/chat into pr-2
[33mccff490[m small changes: making jwt expiry at 24h instead of 2
[33m94774b6[m refactor: full codebase refactor
[33mb79f4ed[m refactor: removed the on file functions with seprate validator
[33m5562edc[m feat: added new validator.go file
[33m4ddd004[m feat: add TLS support for Redis (Upstash compatibility)
[33m6d1b790[m Merge pull request #2 from Srajan-Sanjay-Saxena/main
[33ma83ca1d[m refactor: changed cqrs to cors
[33m85fd291[m Merge branch 'shraj19:main' into main
[33m47f79d9[m refactor: renamed the files and folder
[33m6876fd1[m fix: rename Middleware to middleware (case fix)
[33m7548a68[m feat: auto-boot Redis in dev, fail-fast in production
[33ma5eaec6[m Merge pull request #1 from Srajan-Sanjay-Saxena/main
[33m741237c[m feat: updated the configuration loading
[33m9abfa71[m feat: wire presence updates into WebSocket lifecycle
[33m43d4e51[m feat: add Redis participant cache and message idempotency
[33m1b82306[m docs: rewrite README with comprehensive project documentation
[33m07582f1[m Add docs: rate limiting & caching plan, interview review folder, production roadmap; add middleware rate limiter and cache implementations
[33m8aefb23[m feat: add environment-based logging configuration
[33me8ea888[m feat(publisher) : improve publisher design and add redis publisher
[33m910a722[m solving same site issues for cookies
[33mcd5d1c8[m updating middleware package changes
[33md994c62[m[33m ([m[1;32mfix/misc-errors[m[33m)[m refractor(handler) added common handler struct to nearly all handlers
[33ma53b3bb[m fix(misc): Update for frontend sender username functionality
[33mbabb8f1[m refactor(auth): migrate JWT auth from bearer tokens to HttpOnly cookies
[33mb85dedc[m refractor(ws) : replace ws package with new realtime package
[33m62c7560[m fix(db): replace search_path-based schema selection with explicit schema-qualified queries
[33m17047e5[m refactor(handlers): replace constructor panics with startup validation in main
[33m486eae0[m feat(jwt): enforce strong JWT secret requirements
[33ma7cb137[m refactor(config): improve config loading with validation and defaults
[33mee8c49e[m removing superflous response writer call
[33m5c71a6b[m Merge branch 'main' of github.com:shraj19/chat
[33mdd40306[m adding logging in origin check
[33m0bed4c9[m Add README.md for chat backend application
[33ma84820d[m adding dockerfile
[33m26204c4[m Adding redis and removing docs
[33ma336d79[m Fix : Updating schema adding handlers addid redis presence store
[33m39def11[m fix: correct participant username validation in conversation creation
[33m495a6b7[m test: enable parallel e2e tests with isolated database schemas
[33m2136d94[m feat(conversations): add canonical DM handling, dockertest, and docs
[33mc4391bf[m Mid commit
[33mf56c941[m[33m ([m[1;32mlog[m[33m)[m added conn/session cleanup and new tests
[33m041747d[m organize docs, add tests, added publisher, improved pagination, added conv memebers handler
[33m58cb4ef[m Split chat_notes into compact docs; add index
[33m0e73213[m Added JWTMiddelware and some test changes
[33ma6a920a[m Adding pagination and new Handlers
[33m5b418b6[m Phase 3 completed tested
[33m775fc0b[m Initial phase implementing ws
[33m56fcb9c[m Initial Commit after phase 2
