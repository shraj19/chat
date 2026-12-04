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

// TestRedisMessageBus_DuplicateDelivery verifies that the originating instance
// receives exactly one copy of its own published event (not two).
func TestRedisMessageBus_DuplicateDelivery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	redisContainer, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("failed to start redis container: %v", err)
	}
	t.Cleanup(func() {
		if err := redisContainer.Terminate(context.Background()); err != nil {
			t.Logf("failed to terminate Redis container: %v", err)
		}
	})

	redisAddr, err := redisContainer.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("failed to get redis endpoint: %v", err)
	}

	redisClient := redis.NewClient(&redis.Options{Addr: redisAddr})
	t.Cleanup(func() {
		_ = redisClient.Close()
	})

	if err := redisClient.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis not ready: %v", err)
	}

	hub := NewHub()

	eventCh := make(chan *domain.MessageEvent, 10)
	hub.broadcastHook = func(msg *domain.MessageEvent) {
		eventCh <- msg
	}

	go hub.Run()
	t.Cleanup(func() {
		hub.Stop()
		<-hub.Done()
	})

	bus := NewRedisMessageBus(redisClient)

	sub, err := bus.Subscribe(ctx, hub)
	if err != nil {
		t.Fatalf("subscribe error: %v", err)
	}
	bus.Start(hub, sub)

	t.Cleanup(func() {
		sub.Cancel()
		<-sub.Done()
	})

	select {
	case <-sub.Ready():
	case <-sub.Done():
		t.Fatalf("subscription terminated before ready: %v", sub.Err())
	case <-ctx.Done():
		t.Fatalf("timeout waiting for subscription: %v", ctx.Err())
	}

	event := &domain.MessageEvent{
		Type:             "message",
		ID:               uuid.New().String(),
		SenderID:         uuid.New(),
		SenderUsername:   "testuser",
		ConversationID:   uuid.New(),
		ConversationType: domain.ConversationTypeDM,
		Content:          "Test message",
		CreatedAt:        time.Now(),
		ClientMsgID:      uuid.New().String(),
	}

	if err := bus.Publish(ctx, event); err != nil {
		t.Fatalf("publish error: %v", err)
	}

	// First, wait for the expected event.
	select {
	case received := <-eventCh:
		if received.ID != event.ID {
			t.Fatalf("received unexpected event: got %s, want %s",
				received.ID, event.ID)
		}
	case <-ctx.Done():
		t.Fatalf("origin instance did not receive published event: %v", ctx.Err())
	}

	// Then watch for duplicate deliveries.
	var duplicateCount int
	timer := time.NewTimer(500 * time.Millisecond)
	defer timer.Stop()

collectLoop:
	for {
		select {
		case received := <-eventCh:
			if received.ID == event.ID {
				duplicateCount++
			}
		case <-timer.C:
			break collectLoop
		case <-ctx.Done():
			t.Fatalf("test context expired while checking duplicates: %v", ctx.Err())
		}
	}

	if duplicateCount != 0 {
		t.Errorf("expected exactly one delivery, got %d duplicates",
			duplicateCount)
	}
}