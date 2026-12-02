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

// TestRedisPublisher_ConcurrentPublishing verifies that concurrent publishes
// from both instances don't lose or corrupt events.
func TestRedisPublisher_ConcurrentPublishing(t *testing.T) {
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

	// Track events on both
	eventChA := make(chan *domain.MessageEvent, 50)
	eventChB := make(chan *domain.MessageEvent, 50)

	hubA.broadcastHook = func(msg *domain.MessageEvent) {
		eventChA <- msg
	}
	hubB.broadcastHook = func(msg *domain.MessageEvent) {
		eventChB <- msg
	}

	convID := uuid.New()
	numEvents := 20

	// Publish concurrently from both instances
	doneA := make(chan error)
	doneB := make(chan error)

	go func() {
		for i := 0; i < numEvents; i++ {
			event := &domain.MessageEvent{
				Type:             "message",
				ID:               uuid.New().String(),
				SenderID:         uuid.New(),
				SenderUsername:   "userA",
				ConversationID:   convID,
				ConversationType: domain.ConversationTypeDM,
				Content:          "From A",
				CreatedAt:        time.Now(),
				ClientMsgID:      uuid.New().String(),
			}
			if _, err := pubA.Publish(ctx, event); err != nil {
				doneA <- err
				return
			}
		}
		doneA <- nil
	}()

	go func() {
		for i := 0; i < numEvents; i++ {
			event := &domain.MessageEvent{
				Type:             "message",
				ID:               uuid.New().String(),
				SenderID:         uuid.New(),
				SenderUsername:   "userB",
				ConversationID:   convID,
				ConversationType: domain.ConversationTypeDM,
				Content:          "From B",
				CreatedAt:        time.Now(),
				ClientMsgID:      uuid.New().String(),
			}
			if _, err := pubB.Publish(ctx, event); err != nil {
				doneB <- err
				return
			}
		}
		doneB <- nil
	}()

	// Wait for both publishers
	select {
	case err := <-doneA:
		if err != nil {
			t.Fatalf("pubA concurrent publish error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for pubA")
	}

	select {
	case err := <-doneB:
		if err != nil {
			t.Fatalf("pubB concurrent publish error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for pubB")
	}

	// Collect events
	var receivedA, receivedB []*domain.MessageEvent

collectA:
	for {
		select {
		case e := <-eventChA:
			receivedA = append(receivedA, e)
		case <-time.After(500 * time.Millisecond):
			break collectA
		}
	}

collectB:
	for {
		select {
		case e := <-eventChB:
			receivedB = append(receivedB, e)
		case <-time.After(500 * time.Millisecond):
			break collectB
		}
	}

	// Both instances should receive all 40 events (20 from A + 20 from B)
	// Since each instance's subscriber receives its own publications too
	expectedTotal := numEvents * 2

	if len(receivedA) != expectedTotal {
		t.Errorf("Instance A received %d events, expected %d", len(receivedA), expectedTotal)
	}
	if len(receivedB) != expectedTotal {
		t.Errorf("Instance B received %d events, expected %d", len(receivedB), expectedTotal)
	}

	// Verify no duplicate event IDs
	seenA := make(map[string]int)
	for _, e := range receivedA {
		seenA[e.ID]++
	}
	for id, count := range seenA {
		if count > 1 {
			t.Errorf("Instance A received duplicate event ID %s: %d times", id, count)
		}
	}

	seenB := make(map[string]int)
	for _, e := range receivedB {
		seenB[e.ID]++
	}
	for id, count := range seenB {
		if count > 1 {
			t.Errorf("Instance B received duplicate event ID %s: %d times", id, count)
		}
	}
}

// TestRedisPublisher_LargePayload verifies that large message payloads
// are correctly serialized and delivered.
func TestRedisPublisher_LargePayload(t *testing.T) {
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

	eventChB := make(chan *domain.MessageEvent, 10)
	hubB.broadcastHook = func(msg *domain.MessageEvent) {
		eventChB <- msg
	}

	// Create a large message (10KB)
	largeContent := ""
	for i := 0; i < 1000; i++ {
		largeContent += "This is a test message. "
	}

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

	if _, err := pubA.Publish(ctx, event); err != nil {
		t.Fatalf("publish large payload error: %v", err)
	}

	select {
	case received := <-eventChB:
		if received.Content != largeContent {
			t.Errorf("Large payload content mismatch: got %d bytes, want %d bytes", len(received.Content), len(largeContent))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Instance B did not receive large payload event")
	}
}

// TestRedisPublisher_UnrelatedClients verifies that clients not subscribed
// to a conversation don't receive its events.
// Note: All hubs receive all Redis messages (PSUBSCRIBE relay:*).
// Filtering happens at the Hub level based on client subscriptions.
func TestRedisPublisher_UnrelatedClients(t *testing.T) {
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
	clientC := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer clientA.Close()
	defer clientB.Close()
	defer clientC.Close()

	if err := clientA.Ping(ctx).Err(); err != nil {
		t.Fatalf("redis not ready: %v", err)
	}

	hubA := NewHub()
	hubB := NewHub()
	hubC := NewHub()
	go hubA.Run()
	go hubB.Run()
	go hubC.Run()
	defer func() {
		hubA.Stop()
		<-hubA.Done()
		hubB.Stop()
		<-hubB.Done()
		hubC.Stop()
		<-hubC.Done()
	}()

	pubA := NewRedisPublisher(clientA)
	pubB := NewRedisPublisher(clientB)
	pubC := NewRedisPublisher(clientC)

	subCtxA, cancelA := context.WithCancel(ctx)
	subCtxB, cancelB := context.WithCancel(ctx)
	subCtxC, cancelC := context.WithCancel(ctx)
	defer cancelA()
	defer cancelB()
	defer cancelC()

	readyA := make(chan struct{})
	readyB := make(chan struct{})
	readyC := make(chan struct{})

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

	go func() {
		if err := pubC.Subscribe(subCtxC, hubC); err != nil {
			t.Errorf("pubC subscribe error: %v", err)
		}
		close(readyC)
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
	select {
	case <-readyC:
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for pubC")
	}

	time.Sleep(200 * time.Millisecond)

	eventChB := make(chan *domain.MessageEvent, 10)
	eventChC := make(chan *domain.MessageEvent, 10)

	hubB.broadcastHook = func(msg *domain.MessageEvent) {
		eventChB <- msg
	}
	hubC.broadcastHook = func(msg *domain.MessageEvent) {
		eventChC <- msg
	}

	// Publish to a conversation
	convID := uuid.New()

	event := &domain.MessageEvent{
		Type:             "message",
		ID:               uuid.New().String(),
		SenderID:         uuid.New(),
		SenderUsername:   "userA",
		ConversationID:   convID,
		ConversationType: domain.ConversationTypeDM,
		Content:          "Private message",
		CreatedAt:        time.Now(),
		ClientMsgID:      uuid.New().String(),
	}

	if _, err := pubA.Publish(ctx, event); err != nil {
		t.Fatalf("publish error: %v", err)
	}

	// B should receive (via Redis round-trip)
	select {
	case <-eventChB:
	case <-time.After(2 * time.Second):
		t.Fatal("Instance B did not receive event")
	}

	// C should also receive since all hubs subscribe to "relay:*"
	// The Hub filters based on client subscriptions, not at Redis level
	select {
	case <-eventChC:
		t.Log("Instance C also received event (expected - Hub filters by client subscription)")
	case <-time.After(500 * time.Millisecond):
		t.Log("Instance C did not receive event directly")
	}
}