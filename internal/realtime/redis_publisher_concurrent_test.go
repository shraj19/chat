package realtime

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

	"chat-v2/internal/domain"
)

// TestRedisMessageBus_ConcurrentPublishing verifies that two instances can publish events concurrently
// and that all events are received exactly once by both instances.
func TestRedisMessageBus_ConcurrentPublishing(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Start Redis.
	redisContainer, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("failed to start redis: %v", err)
	}
	t.Cleanup(func() {
		_ = redisContainer.Terminate(context.Background())
	})

	redisAddr, err := redisContainer.Endpoint(ctx, "")
	if err != nil {
		t.Fatalf("failed to get Redis endpoint: %v", err)
	}

	clientA := redis.NewClient(&redis.Options{Addr: redisAddr})
	clientB := redis.NewClient(&redis.Options{Addr: redisAddr})

	t.Cleanup(func() { _ = clientA.Close() })
	t.Cleanup(func() { _ = clientB.Close() })

	if err := clientA.Ping(ctx).Err(); err != nil {
		t.Fatalf("Redis not ready: %v", err)
	}

	// Create hubs and install hooks before subscriptions start.
	hubA := NewHub()
	hubB := NewHub()

	eventChA := make(chan *domain.MessageEvent, 80)
	eventChB := make(chan *domain.MessageEvent, 80)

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
	})
	t.Cleanup(func() {
		hubB.Stop()
		<-hubB.Done()
	})

	// Start independent subscribers.
	busA := NewRedisMessageBus(clientA)
	busB := NewRedisMessageBus(clientB)

	subA, err := busA.Subscribe(ctx, hubA)
	if err != nil {
		t.Fatalf("busA subscribe error: %v", err)
	}
	busA.Start(hubA, subA)
	t.Cleanup(func() {
		subA.Cancel()
		<-subA.Done()
	})

	subB, err := busB.Subscribe(ctx, hubB)
	if err != nil {
		t.Fatalf("busB subscribe error: %v", err)
	}
	busB.Start(hubB, subB)
	t.Cleanup(func() {
		subB.Cancel()
		<-subB.Done()
	})

	waitForReady := func(name string, sub *Subscription) {
		t.Helper()

		select {
		case <-sub.Ready():
		case <-sub.Done():
			t.Fatalf("%s subscription exited before becoming ready: %v", name, sub.Err())
		case <-time.After(5 * time.Second):
			t.Fatalf("timeout waiting for %s subscription", name)
		}
	}

	waitForReady("subA", subA)
	waitForReady("subB", subB)

	// Prepare distinct events before publishing concurrently.
	const numEventsPerInstance = 20

	convID := uuid.New()
	eventsA := make([]*domain.MessageEvent, numEventsPerInstance)
	eventsB := make([]*domain.MessageEvent, numEventsPerInstance)

	expectedIDs := make(map[string]struct{}, numEventsPerInstance*2)

	makeEvent := func(username, content string) *domain.MessageEvent {
		event := &domain.MessageEvent{
			Type:             "message",
			ID:               uuid.New().String(),
			SenderID:         uuid.New(),
			SenderUsername:   username,
			ConversationID:   convID,
			ConversationType: domain.ConversationTypeDM,
			Content:          content,
			CreatedAt:        time.Now(),
			ClientMsgID:      uuid.New().String(),
		}

		expectedIDs[event.ID] = struct{}{}
		return event
	}

	for i := 0; i < numEventsPerInstance; i++ {
		eventsA[i] = makeEvent("userA", "From A")
		eventsB[i] = makeEvent("userB", "From B")
	}

	// Publish from both instances concurrently.
	publish := func(bus *RedisMessageBus, events []*domain.MessageEvent) <-chan error {
		result := make(chan error, 1)

		go func() {
			for _, event := range events {
				if err := bus.Publish(ctx, event); err != nil {
					result <- err
					return
				}
			}
			result <- nil
		}()

		return result
	}

	doneA := publish(busA, eventsA)
	doneB := publish(busB, eventsB)

	for name, result := range map[string]<-chan error{
		"busA": doneA,
		"busB": doneB,
	} {
		select {
		case err := <-result:
			if err != nil {
				t.Fatalf("%s publishing failed: %v", name, err)
			}
		case <-ctx.Done():
			t.Fatalf("timeout waiting for %s publishing: %v", name, ctx.Err())
		}
	}

	// Collect and verify events independently at each instance.
	expectedTotal := numEventsPerInstance * 2

	collectAndVerify := func(
		name string,
		eventCh <-chan *domain.MessageEvent,
	) {
		t.Helper()

		receivedIDs := make(map[string]int, expectedTotal)
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()

		for len(receivedIDs) < expectedTotal {
			select {
			case event := <-eventCh:
				receivedIDs[event.ID]++

			case <-timer.C:
				t.Fatalf(
					"%s received %d unique events, expected %d",
					name,
					len(receivedIDs),
					expectedTotal,
				)
			case <-ctx.Done():
				t.Fatalf("%s test context expired: %v", name, ctx.Err())
			}
		}

		for id := range expectedIDs {
			if receivedIDs[id] != 1 {
				t.Errorf(
					"%s: event %s received %d times, expected exactly once",
					name,
					id,
					receivedIDs[id],
				)
			}
		}
	}

	collectAndVerify("hubA", eventChA)
	collectAndVerify("hubB", eventChB)
}

// TestRedisMessageBus_LargePayload verifies that large message payloads
// are correctly serialized and delivered.
func TestRedisMessageBus_LargePayload(t *testing.T) {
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

	clientA := redis.NewClient(&redis.Options{Addr: redisAddr})
	clientB := redis.NewClient(&redis.Options{Addr: redisAddr})

	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})

	if err := clientA.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis not ready: %v", err)
	}

	hubA := NewHub()
	hubB := NewHub()

	eventChB := make(chan *domain.MessageEvent, 1)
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

	busA := NewRedisMessageBus(clientA)
	busB := NewRedisMessageBus(clientB)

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

	largeContent := strings.Repeat("This is a test message. ", 1000)

	event := &domain.MessageEvent{
		Type:             "message",
		ID:               uuid.New().String(),
		SenderID:         uuid.New(),
		SenderUsername:   "testuser",
		ConversationID:   uuid.New(),
		ConversationType: domain.ConversationTypeDM,
		Content:          largeContent,
		CreatedAt:        time.Now(),
		ClientMsgID:      uuid.New().String(),
	}

	if err := busA.Publish(ctx, event); err != nil {
		t.Fatalf("publish large payload error: %v", err)
	}

	select {
	case received := <-eventChB:
		if received.ID != event.ID {
			t.Fatalf("event ID mismatch: got %q, want %q", received.ID, event.ID)
		}

		if received.Content != largeContent {
			t.Fatalf(
				"payload content mismatch: got %d bytes, want %d bytes",
				len(received.Content),
				len(largeContent),
			)
		}

	case <-ctx.Done():
		t.Fatalf("instance B did not receive large payload: %v", ctx.Err())
	}
}

// TestRedisMessageBus_UnrelatedClients verifies that clients not subscribed
// to a conversation don't receive its events.
// Note: All hubs receive all Redis messages (PSUBSCRIBE relay:*).
// Filtering happens at the Hub level based on client subscriptions.

func TestRedisMessageBus_UnrelatedClients(t *testing.T) {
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
	redisClientC := redis.NewClient(&redis.Options{Addr: redisAddr})

	t.Cleanup(func() {
		_ = redisClientA.Close()
		_ = redisClientB.Close()
		_ = redisClientC.Close()
	})

	if err := redisClientA.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis not ready: %v", err)
	}

	hubA := NewHub()
	hubB := NewHub()
	hubC := NewHub()

	go hubA.Run()
	go hubB.Run()
	go hubC.Run()

	t.Cleanup(func() {
		hubA.Stop()
		<-hubA.Done()
		hubB.Stop()
		<-hubB.Done()
		hubC.Stop()
		<-hubC.Done()
	})

	busA := NewRedisMessageBus(redisClientA)
	busB := NewRedisMessageBus(redisClientB)
	busC := NewRedisMessageBus(redisClientC)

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

	subC, err := busC.Subscribe(ctx, hubC)
	if err != nil {
		subA.Cancel()
		<-subA.Done()
		subB.Cancel()
		<-subB.Done()
		t.Fatalf("busC subscribe error: %v", err)
	}
	busC.Start(hubC, subC)

	t.Cleanup(func() {
		subA.Cancel()
		<-subA.Done()
		subB.Cancel()
		<-subB.Done()
		subC.Cancel()
		<-subC.Done()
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
	waitForReady("subC", subC)

	targetConversation := uuid.New()
	unrelatedConversation := uuid.New()

	clientB := NewClient(nil, uuid.New(), "userB")
	clientC := NewClient(nil, uuid.New(), "userC")

	// Client B subscribes to the target conversation.
	hubB.Subscribe(
		clientB,
		domain.ConversationTypeDM,
		targetConversation,
	)

	// Client C subscribes to a different conversation.
	hubC.Subscribe(
		clientC,
		domain.ConversationTypeDM,
		unrelatedConversation,
	)

	// Consume subscription acknowledgements.
	<-clientB.Send()
	<-clientC.Send()

	event := &domain.MessageEvent{
		Type:             "message",
		ID:               uuid.New().String(),
		SenderID:         uuid.New(),
		SenderUsername:   "userA",
		ConversationID:   targetConversation,
		ConversationType: domain.ConversationTypeDM,
		Content:          "Private message",
		CreatedAt:        time.Now(),
		ClientMsgID:      uuid.New().String(),
	}

	if err := busA.Publish(ctx, event); err != nil {
		t.Fatalf("publish error: %v", err)
	}

	// Client B must receive the event.
	select {
	case payload := <-clientB.Send():
		var received domain.MessageEvent
		if err := json.Unmarshal(payload, &received); err != nil {
			t.Fatalf("failed to decode received event: %v", err)
		}

		if received.ID != event.ID {
			t.Fatalf("wrong event received: got %q, want %q",
				received.ID, event.ID)
		}

	case <-ctx.Done():
		t.Fatal("subscribed client B did not receive event")
	}

	// Client C must not receive the event.
	select {
	case payload := <-clientC.Send():
		t.Fatalf("unsubscribed client C received unexpected message: %s", payload)

	case <-time.After(500 * time.Millisecond):
		// Expected: Hub C filtered out the event.
	}
}
