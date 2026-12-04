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

func receiveEvent(
	t *testing.T,
	ctx context.Context,
	ch <-chan *domain.MessageEvent,
	instance string,
) *domain.MessageEvent {
	t.Helper()

	select {
	case event := <-ch:
		return event
	case <-ctx.Done():
		t.Fatalf("%s did not receive event: %v", instance, ctx.Err())
		return nil
	}
}

// TestRedisMessageBus_CrossInstanceDelivery verifies that an event published by
// Instance A is received by both Instance A and Instance B via Redis Pub/Sub.

func TestRedisMessageBus_CrossInstanceDelivery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	redisContainer, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("failed to start redis container: %v", err)
	}
	t.Cleanup(func() {
		if err := redisContainer.Terminate(context.Background()); err != nil {
			t.Logf("failed to terminate redis container: %v", err)
		}
	})

	redisAddr, err := redisContainer.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("failed to get redis endpoint: %v", err)
	}

	redisClientA := redis.NewClient(&redis.Options{Addr: redisAddr})
	redisClientB := redis.NewClient(&redis.Options{Addr: redisAddr})

	t.Cleanup(func() {
		_ = redisClientA.Close()
		_ = redisClientB.Close()
	})

	if err := redisClientA.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis not ready: %v", err)
	}

	hubA := NewHub()
	hubB := NewHub()

	eventChA := make(chan *domain.MessageEvent, 1)
	eventChB := make(chan *domain.MessageEvent, 1)

	hubA.broadcastHook = func(msg *domain.MessageEvent) {
		eventChA <- msg
	}
	hubB.broadcastHook = func(msg *domain.MessageEvent) {
		eventChB <- msg
	}

	go hubA.Run()
	go hubB.Run()

	t.Cleanup(func() {
		hubA.Stop()
		<-hubA.Done()
		hubB.Stop()
		<-hubB.Done()
	})

	busA := NewRedisMessageBus(redisClientA)
	busB := NewRedisMessageBus(redisClientB)

	subA, err := busA.Subscribe(ctx, hubA)
	if err != nil {
		t.Fatalf("busA subscribe error: %v", err)
	}
	busA.Start(hubA, subA)

	subB, err := busB.Subscribe(ctx, hubB)
	if err != nil {
		subA.Cancel()
		<-subA.Done()
		t.Fatalf("busB subscribe error: %v", err)
	}
	busB.Start(hubB, subB)

	t.Cleanup(func() {
		subA.Cancel()
		<-subA.Done()
		subB.Cancel()
		<-subB.Done()
	})

	waitForReady := func(name string, sub *Subscription) {
		t.Helper()

		select {
		case <-sub.Ready():
		case <-sub.Done():
			t.Fatalf("%s terminated before becoming ready: %v", name, sub.Err())
		case <-ctx.Done():
			t.Fatalf("timeout waiting for %s: %v", name, ctx.Err())
		}
	}

	waitForReady("subA", subA)
	waitForReady("subB", subB)

	event := &domain.MessageEvent{
		Type:             "message",
		ID:               uuid.New().String(),
		SenderID:         uuid.New(),
		SenderUsername:   "testuser",
		ConversationID:   uuid.New(),
		ConversationType: domain.ConversationTypeDM,
		Content:          "Hello from Instance A",
		CreatedAt:        time.Now(),
		ClientMsgID:      uuid.New().String(),
	}

	if err := busA.Publish(ctx, event); err != nil {
		t.Fatalf("busA publish error: %v", err)
	}

	receivedA := receiveEvent(t, ctx, eventChA, "Instance A")
	receivedB := receiveEvent(t, ctx, eventChB, "Instance B")

	if receivedA.ID != event.ID ||
    receivedA.Content != event.Content ||
    receivedA.SenderID != event.SenderID ||
    receivedA.SenderUsername != event.SenderUsername ||
    receivedA.ConversationID != event.ConversationID ||
    receivedA.ConversationType != event.ConversationType ||
    receivedA.ClientMsgID != event.ClientMsgID ||
    receivedA.Type != event.Type ||
    !receivedA.CreatedAt.Equal(event.CreatedAt) {
    t.Errorf("Instance A event mismatch:\ngot: %+v\nwant: %+v", receivedA, event)
}

if receivedB.ID != event.ID ||
    receivedB.Content != event.Content ||
    receivedB.SenderID != event.SenderID ||
    receivedB.SenderUsername != event.SenderUsername ||
    receivedB.ConversationID != event.ConversationID ||
    receivedB.ConversationType != event.ConversationType ||
    receivedB.ClientMsgID != event.ClientMsgID ||
    receivedB.Type != event.Type ||
    !receivedB.CreatedAt.Equal(event.CreatedAt) {
    t.Errorf("Instance B event mismatch:\ngot: %+v\nwant: %+v", receivedB, event)
}
}
