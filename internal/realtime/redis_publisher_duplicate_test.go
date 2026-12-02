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

// TestRedisPublisher_DuplicateDelivery verifies that the originating instance
// receives exactly one copy of its own published event (not two).
func TestRedisPublisher_DuplicateDelivery(t *testing.T) {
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
	defer clientA.Close()

	if err := clientA.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis not ready: %v", err)
	}

	hubA := NewHub()
	go hubA.Run()
	defer func() {
		hubA.Stop()
		<-hubA.Done()
	}()

	pubA := NewRedisPublisher(clientA)

	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	ready := make(chan struct{})
	go func() {
		if err := pubA.Subscribe(subCtx, hubA); err != nil {
			t.Errorf("pubA subscribe error: %v", err)
		}
		close(ready)
	}()

	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for subscription")
	}

	time.Sleep(200 * time.Millisecond)

	// Track events
	eventCh := make(chan *domain.MessageEvent, 10)
	hubA.broadcastHook = func(msg *domain.MessageEvent) {
		eventCh <- msg
	}

	convID := uuid.New()
	event := &domain.MessageEvent{
		Type:             "message",
		ID:               uuid.New().String(),
		SenderID:         uuid.New(),
		SenderUsername:   "testuser",
		ConversationID:   convID,
		ConversationType: domain.ConversationTypeDM,
		Content:          "Test message",
		CreatedAt:        time.Now(),
		ClientMsgID:      uuid.New().String(),
	}

	// Publish from Instance A
	if _, err := pubA.Publish(ctx, event); err != nil {
		t.Fatalf("publish error: %v", err)
	}

	// Collect all events received within a short window
	var receivedEvents []*domain.MessageEvent
	timeout := time.After(500 * time.Millisecond)

collectLoop:
	for {
		select {
		case e := <-eventCh:
			receivedEvents = append(receivedEvents, e)
		case <-timeout:
			break collectLoop
		}
	}

	// Count how many times this specific event ID was received
	count := 0
	for _, e := range receivedEvents {
		if e.ID == event.ID {
			count++
		}
	}

	// The originating instance should receive exactly ONE copy via Redis round-trip
	// If it receives 2, there's a duplicate delivery bug
	if count != 1 {
		t.Errorf("Expected exactly 1 delivery to origin, got %d", count)
		for i, e := range receivedEvents {
			t.Logf("  Event %d: ID=%s, Content=%s", i, e.ID, e.Content)
		}
	}
}