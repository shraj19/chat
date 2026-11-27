# Relay Product Plan

## Vision

Relay is a **multi-mode chat platform** with interest-based matching, random chat, direct messaging, and groups — all with user-controlled privacy.

---

## Chat Modes

| Mode | Description | Identity |
|------|-------------|----------|
| **Interest Matching** | System pairs users sharing interests | Pseudonymous (username) |
| **Random Matching** | Omegle-style stranger chat | Temp alias (user chooses or system-generated) |
| **Direct Chat** | Explicit 1:1 with specific user | Username |
| **Groups** | Join/create interest-based groups | Username |

---

## Identity Model

### Authentication
- **Email:** Required (for auth/recovery), always hidden from others
- **Username:** Required, public identifier
- **Password:** Required

### Profile Visibility (User Controls)

| Field | Visibility Options |
|-------|-------------------|
| Username | Always public (identifier) |
| Email | Always hidden (auth only) |
| Avatar | Everyone / Friends / None |
| Interests | Everyone / Friends / None |
| Bio | Everyone / Friends / None |
| Online Status | Everyone / Friends / None |

- **Default:** User chooses during onboarding

---

## Random Mode Identity

```
┌─────────────────────────────────────────────┐
│         ENTERING RANDOM MATCH               │
├─────────────────────────────────────────────┤
│   Your temporary name:                      │
│   ┌─────────────────────────────────────┐   │
│   │ ShadowFox_4821        [🎲 Randomize]│   │
│   └─────────────────────────────────────┘   │
│   Or type your own: __________________      │
│            [ Start Matching ]               │
└─────────────────────────────────────────────┘
```

- System suggests random alias (adjective + noun + number)
- User can regenerate or type custom temp name
- Real username hidden until they friend each other

---

## Friend System

### Three Paths to Friendship

| Path | Flow |
|------|------|
| **Direct Invite** | User A sends request → User B accepts → Friends |
| **Mutual Click** | Both click "Add Friend" → Instant friends |
| **From Match Chat** | During random/interest chat → Add Friend → follows above logic |

### After Becoming Friends (from a match)

```
┌─────────────────────────────────────────────┐
│     🎉 You're now friends with @maya!       │
├─────────────────────────────────────────────┤
│   [ Continue this chat ]  ← keeps history   │
│   [ Start fresh chat ]    ← clean slate     │
└─────────────────────────────────────────────┘
```

---

## Groups

| Type | Join Method |
|------|-------------|
| **Public** | Anyone can join |
| **Private** | Request → Admin approves |

### Roles (Simple)

```
owner (1)  — full control, delete group
admin (n)  — approve members, kick, manage
member (n) — chat, invite others
```

---

## Interest Tags

- **Predefined list** — users select from available tags
- Used for interest matching and group discovery

---

## Data Model (Conceptual)

```
User
├── id
├── username (permanent, public)
├── email (hidden, auth only)
├── password
├── profile {avatar, bio, interests[]}
├── visibility_settings {avatar, interests, bio, online_status}
└── friends[]

Conversation
├── id
├── type: "random" | "interest" | "dm" | "group"
├── temp_aliases: {user_id: "ShadowFox_4821"}
├── participants[]
├── converted_to_dm: boolean
└── created_at

FriendRequest
├── from_user
├── to_user
├── status: "pending" | "accepted" | "rejected"
└── source: "direct" | "random_match" | "interest_match" | "group"

Group
├── id
├── name
├── type: "public" | "private"
├── owner_id
├── admins[]
├── members[]
└── join_requests[] (private only)
```

---

## Build Phases

### Phase 1: MVP
- [x] Auth (email/username/password)
- [ ] 1:1 Direct Chat UI
- [ ] Friends (invite/accept)
- [ ] Basic profile + visibility settings

### Phase 2: Matching
- [ ] Interest tags selection (profile setup)
- [ ] Interest-based matching
- [ ] Random matching with temp alias
- [ ] Convert match → friends → DM

### Phase 3: Groups & Security
- [ ] Public groups
- [ ] Private groups (admin approval)
- [ ] E2EE

---

## UI Direction

- **2-column layout** (WhatsApp/Telegram style) for MVP
- Sidebar: conversation list
- Main: chat area + input
- Can evolve to 3-column if groups need channel lists

---

*Last updated: 2026-10-17*
