# Group Ownership & Lifecycle — Architectural Implementation Plan

## Current State Analysis

### Schema (`internal/domain/ent/schema/`)
- **Group**: `owner_id` (UUID, required), `type` (public/private), `member_count` (denormalized)
- **GroupMember**: `role` enum = `["admin", "member"]` — **no "owner" role** (ownership tracked on Group.owner_id)
- **GroupJoinRequest**: pending/accepted/rejected requests for private groups

### Repository (`internal/group/repository.go`)
- `GetOrCreateGroup`: creates group + adds creator as `RoleAdmin` (not owner)
- `AddMember`: adds with role (default "member")
- `IsAdmin`: checks `RoleAdmin` in GroupMember
- `RemoveMember`: simple delete, **no safeguards**
- `ApproveJoinRequest` / `RejectJoinRequest`: admin-only via `IsAdmin`

### Handler (`internal/group/handler.go`)
- `Create`, `List`, `Public`, `GetMessages`
- `Join` (public=direct, private=request)
- `PendingRequests`, `ApproveRequest`, `RejectRequest` (admin-only)
- `Leave` (**allows owner to leave — BUG**)
- `Members` (list)

### Missing / Broken
1. **Owner can leave** → group orphaned (no owner, no admin)
2. **No ownership transfer** endpoint
3. **Admins can promote** → should be owner-only
4. **No kick/ban** endpoint
5. **No group delete** endpoint
6. **No last-member cleanup** (delete or archive)
7. **Role enum lacks "owner"** — ownership only on Group table

---

## Decisions

| Decision | Rationale |
|---|---|
| **Add `owner` to GroupMember.role enum** | Single source of truth for permissions; simplifies queries; `Group.owner_id` kept for FK integrity |
| **Owner cannot leave** — must `TransferOwnership` first | Prevents orphaned groups |
| **Only owner can promote to admin** | Clear hierarchy: Owner > Admin > Member |
| **Admin can kick members only** (not admins, not owner) | Prevents admin coups |
| **Owner can kick anyone** (including admins) | Ultimate authority |
| **DeleteGroup** — only owner; cascades members, requests, messages | Clean removal |
| **Last member leaves** → if owner, requires `DeleteGroup`; if non-owner, allowed (group persists) | No accidental data loss |
| **Denormalized `member_count`** updated atomically in TX | Accurate counts for UI |

---

## Required Changes

### 1. Schema — `internal/domain/ent/schema/group_member.go`
```go
// ADD "owner" to role enum
field.Enum("role").Values("owner", "admin", "member").Default("member"),
```

### 2. Schema — `internal/domain/ent/schema/group.go`
- Keep `owner_id` (FK, required) for referential integrity
- Add `deleted_at` (nullable) for soft-delete if preferred, or hard delete

### 3. Repository — `internal/group/repository.go` (new methods)

| Method | Signature | Behavior |
|---|---|---|
| `TransferOwnership` | `(ctx, groupID, currentOwnerID, newOwnerID)` | TX: verify currentOwner is owner; newOwner is member; set Group.owner_id; demote old owner→admin; promote new owner→owner |
| `PromoteToAdmin` | `(ctx, groupID, actorID, targetID)` | Verify actor=owner; target=member; set role=admin |
| `DemoteToMember` | `(ctx, groupID, actorID, targetID)` | Verify actor=owner; target=admin; set role=member |
| `KickMember` | `(ctx, groupID, actorID, targetID)` | Verify actor=owner/admin; target≠owner; if actor=admin, target≠admin; delete membership; decrement member_count |
| `DeleteGroup` | `(ctx, groupID, ownerID)` | Verify owner; TX: delete members, join_requests, messages (or mark group deleted), delete group |
| `LeaveGroup` (updated) | `(ctx, groupID, userID)` | **Reject if user is owner**; else delete membership; if last member → delete group |
| `GetRole` | `(ctx, groupID, userID)` → `Role` | Helper for permission checks |

### 4. Errors — `internal/group/repository.go` (add)
```go
ErrOwnerCannotLeave      = errors.New("owner must transfer ownership before leaving")
ErrNotGroupOwner         = errors.New("user is not the group owner")
ErrCannotKickOwner       = errors.New("cannot kick the group owner")
ErrCannotKickAdmin       = errors.New("admins cannot kick other admins")
ErrCannotPromoteAdmin    = errors.New("only the owner can promote to admin")
ErrCannotDemoteOwner     = errors.New("cannot demote the group owner")
ErrGroupNotEmpty         = errors.New("group has members; transfer or delete first")
```

### 5. Handler — `internal/group/handler.go` (new endpoints)

| Endpoint | Method | Path | Auth | Description |
|---|---|---|---|---|
| `TransferOwnership` | POST | `/api/group/{id}/transfer` | Owner | Body: `{ "new_owner_id": "uuid" }` |
| `PromoteToAdmin` | POST | `/api/group/{id}/members/{userId}/promote` | Owner | Promote member → admin |
| `DemoteToMember` | POST | `/api/group/{id}/members/{userId}/demote` | Owner | Demote admin → member |
| `KickMember` | POST | `/api/group/{id}/members/{userId}/kick` | Owner/Admin | Kick member (admin can't kick admin/owner) |
| `DeleteGroup` | DELETE | `/api/group/{id}` | Owner | Hard delete group + all data |
| `Leave` (updated) | POST | `/api/group/{id}/leave` | Member | **403 if owner** |

### 6. DTOs — `internal/group/dto.go` (add)
```go
type TransferOwnershipRequest struct {
    NewOwnerID uuid.UUID `json:"new_owner_id" validate:"required"`
}
type KickMemberRequest struct {
    // empty body, userId in path
}
type DeleteGroupResponse struct {
    Success bool `json:"success"`
}
```

### 7. Tests — `internal/group/handler_test.go` & `repository_test.go`
- Owner leave → 403
- Transfer ownership → success, roles swapped
- Owner promote/demote → success; non-owner → 403
- Admin kick member → success; admin kick admin → 403; member kick → 403
- Delete group → success; non-owner → 403
- Last member (non-owner) leave → group persists
- Last member (owner) leave → 403 (must delete)

---

## File Touch Map

```
internal/domain/ent/schema/
├── group_member.go          ← ADD "owner" to role enum
├── group.go                 ← (optional) add deleted_at for soft-delete

internal/group/
├── dto.go                   ← ADD TransferOwnershipRequest, KickMemberRequest, DeleteGroupResponse
├── repository.go            ← ADD 7 new methods + 6 new errors
├── handler.go               ← ADD 6 new handler funcs + update Leave
├── handler_test.go          ← ADD tests for all new endpoints
├── repository_test.go       ← ADD tests for all new repo methods

// After schema change: run `go generate ./internal/domain/ent/...` to regenerate ent code
```

---

## Implementation Order

1. **Schema** → `go generate` → compile check
2. **Repository errors + methods** (unit-testable w/o DB)
3. **Handler endpoints** (wire repo methods)
4. **Integration tests** (DB required)
5. **Manual verification** via `go test ./internal/group/... -v`

---

## Acceptance Criteria (MVP)

- [ ] Owner cannot leave group (403 with clear error)
- [ ] Owner can transfer ownership to any member
- [ ] Only owner can promote member → admin
- [ ] Only owner can demote admin → member
- [ ] Admin can kick members (not admins, not owner)
- [ ] Owner can kick anyone (including admins)
- [ ] Owner can delete group (cascades all data)
- [ ] Members can leave freely (group persists)
- [ ] All admin operations return 403 for non-authorized roles
- [ ] `member_count` stays accurate
- [ ] All existing tests pass + new tests cover scenarios