package realtime

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

	"chat-v2/internal/domain"
)

// TestRedisMessageBus_ConversationIsolation verifies that events are only delivered
// to subscribers of the correct conversation.
func TestRedisMessageBus_ConversationIsolation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	container, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("start redis: %v", err)
	}
	t.Cleanup(func() {
		_ = container.Terminate(context.Background())
	})

	addr, err := container.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("redis endpoint: %v", err)
	}

	clientA := redis.NewClient(&redis.Options{Addr: addr})
	clientB := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})

	hubA := NewHub()
	hubB := NewHub()

	go hubA.Run()
	go hubB.Run()

	t.Cleanup(func() {
		hubA.Stop()
		<-hubA.Done()
		hubB.Stop()
		<-hubB.Done()
	})

	busA := NewRedisMessageBus(clientA)
	busB := NewRedisMessageBus(clientB)

	subA, err := busA.Subscribe(ctx, hubA)
	if err != nil {
		t.Fatalf("subscribe A: %v", err)
	}
	// Start the subscription for busA after successful subscription creation
	busA.Start(hubA, subA)

	subB, err := busB.Subscribe(ctx, hubB)
	if err != nil {
		t.Fatalf("subscribe B: %v", err)
	}
	// Start the subscription for busB after successful subscription creation
	busB.Start(hubB, subB)

	t.Cleanup(func() {
		subA.Cancel()
		<-subA.Done()
		subB.Cancel()
		<-subB.Done()
	})

	for name, sub := range map[string]*Subscription{
		"A": subA,
		"B": subB,
	} {
		select {
		case <-sub.Ready():
		case <-sub.Done():
			t.Fatalf("subscription %s terminated: %v", name, sub.Err())
		case <-ctx.Done():
			t.Fatalf("subscription %s readiness timeout", name)
		}
	}

	dmConvID := uuid.New()
	groupConvID := uuid.New()

	// Two clients on the same Hub, subscribed to different conversations.
	dmClient := NewClient(nil, uuid.New(), "dm-user")
	groupClient := NewClient(nil, uuid.New(), "group-user")

	hubB.Subscribe(dmClient, domain.ConversationTypeDM, dmConvID)
	hubB.Subscribe(groupClient, domain.ConversationTypeGroup, groupConvID)

	// Consume subscription acknowledgements.
	for name, client := range map[string]*Client{
		"DM":    dmClient,
		"Group": groupClient,
	} {
		select {
		case <-client.Send():
		case <-ctx.Done():
			t.Fatalf("%s client subscription acknowledgement timeout", name)
		}
	}

	dmEvent := &domain.MessageEvent{
		Type:             "message",
		ID:               uuid.NewString(),
		SenderID:         uuid.New(),
		SenderUsername:   "user1",
		ConversationID:   dmConvID,
		ConversationType: domain.ConversationTypeDM,
		Content:          "DM message",
		CreatedAt:        time.Now(),
		ClientMsgID:      uuid.NewString(),
	}

	groupEvent := &domain.MessageEvent{
		Type:             "message",
		ID:               uuid.NewString(),
		SenderID:         uuid.New(),
		SenderUsername:   "user2",
		ConversationID:   groupConvID,
		ConversationType: domain.ConversationTypeGroup,
		Content:          "Group message",
		CreatedAt:        time.Now(),
		ClientMsgID:      uuid.NewString(),
	}

	if err := busA.Publish(ctx, dmEvent); err != nil {
		t.Fatalf("publish DM event: %v", err)
	}

	if err := busA.Publish(ctx, groupEvent); err != nil {
		t.Fatalf("publish Group event: %v", err)
	}

	// DM client must receive the DM event.
	select {
	case payload := <-dmClient.Send():
		var received domain.MessageEvent
		if err := json.Unmarshal(payload, &received); err != nil {
			t.Fatalf("unmarshal DM event: %v", err)
		}
		if received.ID != dmEvent.ID {
			t.Fatalf("DM client received wrong event: got %s, want %s",
				received.ID, dmEvent.ID)
		}
	case <-ctx.Done():
		t.Fatal("DM client did not receive its event")
	}

	// Group client must receive the Group event.
	select {
	case payload := <-groupClient.Send():
		var received domain.MessageEvent
		if err := json.Unmarshal(payload, &received); err != nil {
			t.Fatalf("unmarshal Group event: %v", err)
		}
		if received.ID != groupEvent.ID {
			t.Fatalf("Group client received wrong event: got %s, want %s",
				received.ID, groupEvent.ID)
		}
	case <-ctx.Done():
		t.Fatal("Group client did not receive its event")
	}

	// Neither client should receive the other conversation's event.
	select {
	case payload := <-dmClient.Send():
		t.Fatalf("DM client received unexpected payload: %s", payload)
	case <-time.After(300 * time.Millisecond):
	}

	select {
	case payload := <-groupClient.Send():
		t.Fatalf("Group client received unexpected payload: %s", payload)
	case <-time.After(300 * time.Millisecond):
	}
}
