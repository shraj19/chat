package group

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	entgroup "chat-v2/internal/domain/ent/group"
	"chat-v2/internal/domain/ent/groupjoinrequest"
	"chat-v2/internal/domain/ent/groupmember"
)

func TestToGroupResponse(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	g := &ent.Group{
		ID:          uuid.New(),
		Name:        "Test Group",
		Type:        entgroup.TypePublic,
		OwnerID:     uuid.New(),
		MemberCount: 5,
		CreatedAt:   now,
	}
	resp := toGroupResponse(g)
	if resp.ID != g.ID || resp.Name != g.Name || resp.OwnerID != g.OwnerID {
		t.Errorf("response mismatch: %+v", resp)
	}
	if resp.Type != "public" {
		t.Errorf("Type = %q, want public", resp.Type)
	}
	if resp.MemberCount != 5 {
		t.Errorf("MemberCount = %d, want 5", resp.MemberCount)
	}
}

func TestToGroupResponse_Private(t *testing.T) {
	g := &ent.Group{ID: uuid.New(), Name: "Private", Type: entgroup.TypePrivate, OwnerID: uuid.New()}
	resp := toGroupResponse(g)
	if resp.Type != "private" {
		t.Errorf("Type = %q, want private", resp.Type)
	}
}

func TestToGroupResponseList_Nil(t *testing.T) {
	list := toGroupResponseList(nil)
	if list == nil || len(list) != 0 {
		t.Errorf("expected non-nil empty slice, got %v", list)
	}
}

func TestToGroupMemberResponse(t *testing.T) {
	now := time.Now().UTC()
	m := &ent.GroupMember{
		ID:       uuid.New(),
		UserID:   uuid.New(),
		GroupID:  uuid.New(),
		Role:     groupmember.RoleAdmin,
		JoinedAt: now,
	}
	resp := toGroupMemberResponse(m)
	if resp.ID != m.ID || resp.UserID != m.UserID || resp.GroupID != m.GroupID {
		t.Errorf("response mismatch: %+v", resp)
	}
	if resp.Role != "admin" {
		t.Errorf("Role = %q, want admin", resp.Role)
	}
}

func TestToJoinRequestResponse(t *testing.T) {
	now := time.Now().UTC()
	handledBy := uuid.New()
	r := &ent.GroupJoinRequest{
		ID:        uuid.New(),
		UserID:    uuid.New(),
		GroupID:   uuid.New(),
		Status:    groupjoinrequest.StatusAccepted,
		CreatedAt: now,
		HandledBy: &handledBy,
		HandledAt: &now,
	}
	resp := toJoinRequestResponse(r)
	if resp.ID != r.ID || resp.Status != "accepted" {
		t.Errorf("response mismatch: %+v", resp)
	}
	if resp.HandledBy == nil || *resp.HandledBy != handledBy {
		t.Errorf("HandledBy = %v, want %s", resp.HandledBy, handledBy)
	}
}

func TestToJoinRequestResponse_NilAudit(t *testing.T) {
	r := &ent.GroupJoinRequest{
		ID:        uuid.New(),
		UserID:    uuid.New(),
		GroupID:   uuid.New(),
		Status:    groupjoinrequest.StatusPending,
		CreatedAt: time.Now().UTC(),
	}
	resp := toJoinRequestResponse(r)
	if resp.HandledBy != nil || resp.HandledAt != nil {
		t.Errorf("expected nil audit fields, got handledBy=%v handledAt=%v", resp.HandledBy, resp.HandledAt)
	}
}

func TestToJoinRequestResponseList_Nil(t *testing.T) {
	list := toJoinRequestResponseList(nil)
	if list == nil || len(list) != 0 {
		t.Errorf("expected non-nil empty slice, got %v", list)
	}
}