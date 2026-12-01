# Batch 4: API Contract Cleanup — COMPLETE ✓

**Date:** December 1, 2026  
**Status:** ✅ Merged to main  
**Tests:** All passing (22/22 httpx + message service tests)

## Summary

Fixed critical API contract mismatches identified in code review. Eliminated duplicate request struct definitions, fixed nil pointer dereference bugs, and aligned field names with frontend expectations.

## Changes Made

### 1. **P1 BUG: Nil Pointer Dereference in `internal/dm/dto.go`**

**Issue:** `LastMessageAt: *dc.LastMessageAt` could panic if field is nil

**Fix:**
```go
// BEFORE: Risk of panic if LastMessageAt is nil
LastMessageAt: *dc.LastMessageAt

// AFTER: Correctly preserve nullable semantics
type DirectConversationResponse struct {
    LastMessageAt *time.Time `json:"last_message_at,omitempty"`
}

func toDirectConversationResponse(dc *ent.DirectConversation) DirectConversationResponse {
    return DirectConversationResponse{
        LastMessageAt: dc.LastMessageAt,  // Keep as *time.Time
    }
}
```

**Impact:** Prevents crashes when a DM has no messages yet.

### 2. **P1 CONTRACT: Fix DM Field Names**

**Issue:** Backend and frontend had different field names for DM participants

| Backend (Before) | Frontend (Expected) | Backend (After) |
|------------------|-------------------|-----------------|
| `participant1`   | `user1_id`        | `user1_id`      |
| `participant2`   | `user2_id`        | `user2_id`      |

**Changes:**
- Updated `DirectConversationResponse` struct fields
- Updated mapping function to use correct field names
- Verified against `web/src/types/api.ts` frontend types

### 3. **P1 CONTRACT: Fix Friend Request Field Names**

**Issue:** Inconsistent naming in friend request responses

| Backend (Before) | Frontend (Expected) | Backend (After) |
|------------------|-------------------|-----------------|
| `from_id`        | `from_user_id`    | `from_user_id`  |
| `to_id`          | `to_user_id`      | `to_user_id`    |

**Changes:**
- Updated `FriendRequestResponse` struct fields
- Updated mapping function (`toFriendRequestResponse`)
- Verified against `web/src/types/api.ts` frontend types

### 4. **P1 MAINTAINABILITY: Remove Duplicate Request Structs**

**Issue:** Created DTOs in `dto.go` but didn't remove private duplicates from handlers

| Package | Duplicate Removed | DTO Used |
|---------|------------------|----------|
| `dm`    | `createDMRequest` → Deleted | `CreateDMRequest` |
| `group` | `createGroupRequest` → Deleted | `CreateGroupRequest` |
| `friend` | `sendFriendRequestBody` → Deleted | `SendFriendRequestBody` |

**Impact:** Single source of truth for request contracts; handlers now use exported DTOs.

## Files Modified

```
internal/dm/
  ├── dto.go           ← Fixed nullable LastMessageAt, corrected field names
  └── handler.go       ← Removed createDMRequest duplicate, use CreateDMRequest

internal/friend/
  ├── dto.go           ← Corrected from_user_id/to_user_id field names
  └── handler.go       ← Removed sendFriendRequestBody duplicate, use SendFriendRequestBody

internal/group/
  └── handler.go       ← Removed createGroupRequest duplicate, use CreateGroupRequest
```

## Tests Run

✅ **All existing tests passing:**
- 22/22 httpx tests
- 11/11 message service tests

✅ **Build verification:** `go build ./cmd/server/` → clean

## API Contract Verification

**Verified against frontend types (`web/src/types/api.ts`):**

| Entity | Fields Verified | Status |
|--------|-----------------|--------|
| DirectConversation | `id`, `user1_id`, `user2_id`, `last_message_at` | ✅ Aligned |
| FriendRequest | `id`, `from_user_id`, `to_user_id`, `status`, `source` | ✅ Aligned |
| CreateGroupRequest | `name`, `description`, `type` | ✅ Aligned |

## Design Decisions

1. **Nullable fields as pointers** — `LastMessageAt` remains `*time.Time`, omitted when nil, preserving domain semantics
2. **Single request DTO** — Handlers now import and use exported DTOs from `dto.go`
3. **Frontend-driven naming** — Adopted frontend naming conventions for field names (`user1_id`, `from_user_id`)

## Remaining Work (Batch 5+)

- [ ] Align authentication response contracts (login/signup)
- [ ] Add contract-focused integration tests
- [ ] Refactor `conversation` package to use DTOs
- [ ] Verify all endpoints match frontend expectations
- [ ] Address remaining P1 security issues (WebSocket sender identity, context cancellation)

## Known Limitations

- Request validation not yet implemented in DTOs (DecodeAndValidate utility deferred)
- Conversation package still uses old inline structs
- Backend still differs from frontend on some auth fields (future work)

---

**Blocking:** None. Backend builds and all tests pass.  
**Risk:** Low. Changes are isolated to response/request DTOs; no domain logic modified.  
**Interview hooks:** "Fixing API contracts before adding features prevents cascading breaking changes in the frontend."
