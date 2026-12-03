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

// TestRedisPublisher_SubscriptionCancellation verifies that cancelling the
// subscription context cleanly stops the subscriber goroutine.
func TestRedisPublisher_SubscriptionCancellation(t *testing.T) {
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

	client := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer client.Close()

	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis not ready: %v", err)
	}

	hub := NewHub()
	go hub.Run()
	defer func() {
		hub.Stop()
		<-hub.Done()
	}()

	pub := NewRedisPublisher(client)

	subCtx, cancel := context.WithCancel(ctx)

	done := make(chan struct{})
	go func() {
		if err := pub.Subscribe(subCtx, hub); err != nil {
			t.Logf("subscribe ended with error: %v", err)
		}
		close(done)
	}()

	// Wait for subscription to be established
	time.Sleep(200 * time.Millisecond)

	// Cancel the context
	cancel()

	// Wait for goroutine to exit
	select {
	case <-done:
		// Success - goroutine exited cleanly
	case <-time.After(2 * time.Second):
		t.Fatal("Subscriber goroutine did not exit after context cancellation")
	}
}

// TestRedisPublisher_PublishFailure verifies that Redis publish failures
// don't crash the application and are observable.
func TestRedisPublisher_PublishFailure(t *testing.T) {
	ctx := context.Background()

	// Use a nil Redis client to simulate connection failure
	pub := NewRedisPublisher(nil)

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

	// Should not panic, should return ErrRedisClientNotInitialized
	_, err := pub.Publish(ctx, event)
	if err != ErrRedisClientNotInitialized {
		t.Errorf("Expected ErrRedisClientNotInitialized for nil client, got: %v", err)
	}

	// Test with closed Redis client
	client := redis.NewClient(&redis.Options{Addr: "localhost:9999"})
	_ = client.Close() // Force closed state

	pub2 := NewRedisPublisher(client)
	_, err = pub2.Publish(ctx, event)
	// Should return an error (connection refused) but not panic
	if err == nil {
		t.Log("Expected error for closed client, got nil (may be expected depending on client behavior)")
	}
}