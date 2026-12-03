package dm

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
)

func TestToDirectConversationResponse(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	dc := &ent.DirectConversation{
		ID:            uuid.New(),
		User1ID:       uuid.New(),
		User2ID:       uuid.New(),
		LastMessageAt: &now,
		CreatedAt:     now,
	}

	resp := toDirectConversationResponse(dc)
	if resp.ID != dc.ID {
		t.Errorf("ID = %s, want %s", resp.ID, dc.ID)
	}
	if resp.User1ID != dc.User1ID || resp.User2ID != dc.User2ID {
		t.Errorf("user IDs mismatch: got (%s,%s), want (%s,%s)", resp.User1ID, resp.User2ID, dc.User1ID, dc.User2ID)
	}
	if resp.LastMessageAt == nil || !resp.LastMessageAt.Equal(now) {
		t.Errorf("LastMessageAt = %v, want %v", resp.LastMessageAt, now)
	}
	if !resp.CreatedAt.Equal(now) {
		t.Errorf("CreatedAt = %v, want %v", resp.CreatedAt, now)
	}
}

func TestToDirectConversationResponse_NilLastMessage(t *testing.T) {
	dc := &ent.DirectConversation{
		ID:        uuid.New(),
		User1ID:   uuid.New(),
		User2ID:   uuid.New(),
		CreatedAt: time.Now().UTC(),
	}
	resp := toDirectConversationResponse(dc)
	if resp.LastMessageAt != nil {
		t.Errorf("LastMessageAt = %v, want nil", resp.LastMessageAt)
	}
}

func TestToDirectConversationResponseList(t *testing.T) {
	now := time.Now().UTC()
	dcs := []*ent.DirectConversation{
		{ID: uuid.New(), User1ID: uuid.New(), User2ID: uuid.New(), CreatedAt: now},
		{ID: uuid.New(), User1ID: uuid.New(), User2ID: uuid.New(), CreatedAt: now},
	}
	list := toDirectConversationResponseList(dcs)
	if len(list) != 2 {
		t.Fatalf("len = %d, want 2", len(list))
	}
	for i, dc := range dcs {
		if list[i].ID != dc.ID {
			t.Errorf("list[%d].ID = %s, want %s", i, list[i].ID, dc.ID)
		}
	}
}

func TestToDirectConversationResponseList_Nil(t *testing.T) {
	list := toDirectConversationResponseList(nil)
	if list == nil {
		t.Fatal("expected non-nil empty slice")
	}
	if len(list) != 0 {
		t.Errorf("len = %d, want 0", len(list))
	}
}