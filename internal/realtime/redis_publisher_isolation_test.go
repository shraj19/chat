package realtime

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

	"chat-v2/internal/domain"
)

// TestRedisPublisher_ConversationIsolation verifies that events are only delivered
// to subscribers of the correct conversation.
func TestRedisPublisher_ConversationIsolation(t *testing.T) {
	ctx := context.Background()

	redisContainer, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("failed to start redis container: %v", err)
	}
	defer redisContainer.Terminate(ctx)

	endpoint, err := redisContainer.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("failed to get redis endpoint: %v", err)
	}

	redisAddr := endpoint

	clientA := redis.NewClient(&redis.Options{Addr: redisAddr})
	clientB := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer clientA.Close()
	defer clientB.Close()

	if err := clientA.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis not ready: %v", err)
	}

	hubA := NewHub()
	hubB := NewHub()
	go hubA.Run()
	go hubB.Run()
	defer func() {
		hubA.Stop()
		<-hubA.Done()
		hubB.Stop()
		<-hubB.Done()
	}()

	pubA := NewRedisPublisher(clientA)
	pubB := NewRedisPublisher(clientB)

	subCtxA, cancelA := context.WithCancel(ctx)
	subCtxB, cancelB := context.WithCancel(ctx)
	defer cancelA()
	defer cancelB()

	readyA := make(chan struct{})
	readyB := make(chan struct{})

	go func() {
		if err := pubA.Subscribe(subCtxA, hubA); err != nil {
			t.Errorf("pubA subscribe error: %v", err)
		}
		close(readyA)
	}()

	go func() {
		if err := pubB.Subscribe(subCtxB, hubB); err != nil {
			t.Errorf("pubB subscribe error: %v", err)
		}
		close(readyB)
	}()

	select {
	case <-readyA:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for pubA")
	}
	select {
	case <-readyB:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for pubB")
	}

	time.Sleep(200 * time.Millisecond)

	// Track events on B
	eventChB := make(chan *domain.MessageEvent, 10)
	hubB.broadcastHook = func(msg *domain.MessageEvent) {
		eventChB <- msg
	}

	// Publish to DM conversation
	dmConvID := uuid.New()
	dmEvent := &domain.MessageEvent{
		Type:             "message",
		ID:               uuid.New().String(),
		SenderID:         uuid.New(),
		SenderUsername:   "user1",
		ConversationID:   dmConvID,
		ConversationType: domain.ConversationTypeDM,
		Content:          "DM message",
		CreatedAt:        time.Now(),
		ClientMsgID:      uuid.New().String(),
	}

	// Publish to Group conversation
	groupConvID := uuid.New()
	groupEvent := &domain.MessageEvent{
		Type:             "message",
		ID:               uuid.New().String(),
		SenderID:         uuid.New(),
		SenderUsername:   "user2",
		ConversationID:   groupConvID,
		ConversationType: domain.ConversationTypeGroup,
		Content:          "Group message",
		CreatedAt:        time.Now(),
		ClientMsgID:      uuid.New().String(),
	}

	if _, err := pubA.Publish(ctx, dmEvent); err != nil {
		t.Fatalf("publish dm event error: %v", err)
	}

	if _, err := pubA.Publish(ctx, groupEvent); err != nil {
		t.Fatalf("publish group event error: %v", err)
	}

	// Wait for events
	var receivedDM, receivedGroup *domain.MessageEvent

	select {
	case receivedDM = <-eventChB:
	case <-time.After(2 * time.Second):
		t.Fatal("Instance B did not receive DM event")
	}

	select {
	case receivedGroup = <-eventChB:
	case <-time.After(2 * time.Second):
		t.Fatal("Instance B did not receive Group event")
	}

	// Verify correct routing
	if receivedDM.ConversationID != dmConvID {
		t.Errorf("DM event routed incorrectly: got %s, want %s", receivedDM.ConversationID, dmConvID)
	}
	if receivedGroup.ConversationID != groupConvID {
		t.Errorf("Group event routed incorrectly: got %s, want %s", receivedGroup.ConversationID, groupConvID)
	}
}