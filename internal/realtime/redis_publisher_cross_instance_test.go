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

// TestRedisPublisher_CrossInstanceDelivery verifies that an event published by
// Instance A is received by both Instance A and Instance B via Redis Pub/Sub.
func TestRedisPublisher_CrossInstanceDelivery(t *testing.T) {
	ctx := context.Background()

	// Start Redis container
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

	// Create two independent Redis clients (simulating two server instances)
	clientA := redis.NewClient(&redis.Options{Addr: redisAddr})
	clientB := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer clientA.Close()
	defer clientB.Close()

	// Verify Redis is ready
	if err := clientA.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis not ready: %v", err)
	}

	// Create two independent Hubs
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

	// Create publishers
	pubA := NewRedisPublisher(clientA)
	pubB := NewRedisPublisher(clientB)

	// Subscribe both publishers to the hub
	subCtxA, cancelA := context.WithCancel(ctx)
	subCtxB, cancelB := context.WithCancel(ctx)
	defer cancelA()
	defer cancelB()

	// Wait for subscription readiness - use a sync mechanism
	readyA := make(chan struct{})
	readyB := make(chan struct{})

	// Wrap Subscribe to signal readiness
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

	// Wait for both subscriptions to be ready
	select {
	case <-readyA:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for pubA subscription readiness")
	}

	select {
	case <-readyB:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for pubB subscription readiness")
	}

	// Small delay to ensure PSUBSCRIBE is fully processed
	time.Sleep(200 * time.Millisecond)

	// Track received events
	eventChA := make(chan *domain.MessageEvent, 10)
	eventChB := make(chan *domain.MessageEvent, 10)

	// Use broadcast hook to capture events
	hubA.broadcastHook = func(msg *domain.MessageEvent) {
		eventChA <- msg
	}
	hubB.broadcastHook = func(msg *domain.MessageEvent) {
		eventChB <- msg
	}

	// Create a test event
	convID := uuid.New()
	event := &domain.MessageEvent{
		Type:             "message",
		ID:               uuid.New().String(),
		SenderID:         uuid.New(),
		SenderUsername:   "testuser",
		ConversationID:   convID,
		ConversationType: domain.ConversationTypeDM,
		Content:          "Hello from Instance A",
		CreatedAt:        time.Now(),
		ClientMsgID:      uuid.New().String(),
	}

	// Publish from Instance A
	if _, err := pubA.Publish(ctx, event); err != nil {
		t.Fatalf("pubA publish error: %v", err)
	}

	// Wait for both instances to receive the event
	var receivedA, receivedB *domain.MessageEvent

	select {
	case receivedA = <-eventChA:
	case <-time.After(2 * time.Second):
		t.Fatal("Instance A did not receive the event")
	}

	select {
	case receivedB = <-eventChB:
	case <-time.After(2 * time.Second):
		t.Fatal("Instance B did not receive the event")
	}

	// Verify both received the same event
	if receivedA.ID != event.ID {
		t.Errorf("Instance A received wrong event ID: got %s, want %s", receivedA.ID, event.ID)
	}
	if receivedB.ID != event.ID {
		t.Errorf("Instance B received wrong event ID: got %s, want %s", receivedB.ID, event.ID)
	}

	if receivedA.Content != event.Content {
		t.Errorf("Instance A content mismatch: got %s, want %s", receivedA.Content, event.Content)
	}
	if receivedB.Content != event.Content {
		t.Errorf("Instance B content mismatch: got %s, want %s", receivedB.Content, event.Content)
	}
}