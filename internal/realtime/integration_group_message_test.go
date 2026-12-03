package realtime

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain"
	"chat-v2/internal/domain/ent"
	"chat-v2/internal/group"
	"chat-v2/internal/message"
	"chat-v2/internal/testutil"
)

// TestIntegration_GroupCreateAddMembersSendMessage verifies the full flow:
// create group -> add members -> send message via service -> broadcast intercepted.
func TestIntegration_GroupCreateAddMembersSendMessage(t *testing.T) {
	pg, err := testutil.StartPostgres(context.Background())
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(func() { pg.Close(context.Background()) })

	client := testutil.NewEntClient(t, pg.DSN)
	t.Cleanup(func() { _ = testutil.CleanupEntData(context.Background(), client) })
	ctx := context.Background()

	owner := createITUser(t, client, "owner")
	member1 := createITUser(t, client, "m1")

	groupRepo := group.NewRepository(client)
	msgRepo := message.NewPostgresRepository(client)

	// Create group (owner becomes member) + add member1.
	grp, _, err := groupRepo.GetOrCreateGroup(ctx, "IT Group", "", owner.ID, "public")
	if err != nil {
		t.Fatalf("GetOrCreateGroup failed: %v", err)
	}
	if _, err := groupRepo.AddMember(ctx, grp.ID, member1.ID, "member"); err != nil {
		t.Fatalf("AddMember failed: %v", err)
	}

	// Hub + local publisher + broadcast hook to intercept. The hook may be
	// called from the hub goroutine, so deliver via a channel.
	hub := NewHub()
	go hub.Run()
	t.Cleanup(hub.Stop)

	broadcastCh := make(chan *domain.MessageEvent, 1)
	hub.broadcastHook = func(e *domain.MessageEvent) {
		select {
		case broadcastCh <- e:
		default:
		}
	}

	pub := NewLocalPublisher(hub)
	svc := message.NewService(msgRepo, nil, groupRepo, pub)

	// Send a message as owner.
	ev, err := svc.Send(ctx, owner.ID, grp.ID, domain.ConversationTypeGroup, "hello group", owner.Username, "client-1")
	if err != nil {
		t.Fatalf("Send failed: %v", err)
	}
	if ev == nil || ev.Content != "hello group" {
		t.Fatalf("event = %+v, want content='hello group'", ev)
	}

	// Broadcast hook should fire; wait for it with a timeout.
	var got *domain.MessageEvent
	select {
	case got = <-broadcastCh:
	case <-time.After(2 * time.Second):
		t.Fatal("broadcast hook not called within 2s")
	}
	if got.ID != ev.ID || got.Content != "hello group" {
		t.Errorf("broadcast = %+v, want id=%s content='hello group'", got, ev.ID)
	}

	// Verify message persisted with group_id.
	latest, err := msgRepo.GetLatestByGroupID(ctx, grp.ID)
	if err != nil {
		t.Fatalf("GetLatestByGroupID failed: %v", err)
	}
	if latest == nil || latest.Content != "hello group" {
		t.Errorf("latest = %+v, want content='hello group'", latest)
	}
	if latest.GroupID == nil || *latest.GroupID != grp.ID {
		t.Errorf("latest.GroupID = %v, want %s", latest.GroupID, grp.ID)
	}

	// Verify member count is 2 (owner + member1).
	updated, err := groupRepo.GetByID(ctx, grp.ID)
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if updated == nil {
		t.Fatal("GetByID returned nil group")
	}
	if updated.MemberCount != 2 {
		t.Errorf("member_count = %d, want 2", updated.MemberCount)
	}
}

func createITUser(t *testing.T, client *ent.Client, prefix string) *ent.User {
	t.Helper()
	uid := uuid.New()
	u, err := client.User.Create().
		SetID(uid).
		SetUsername(prefix + "_" + uid.String()[:8]).
		SetEmail(prefix + "_" + uid.String()[:8] + "@example.com").
		SetPasswordHash("hashed").
		Save(context.Background())
	if err != nil {
		t.Fatalf("create user failed: %v", err)
	}
	return u
}