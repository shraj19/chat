package realtime

import (
    "context"
    "errors"
    "testing"
    "time"

    "github.com/google/uuid"
    "github.com/redis/go-redis/v9"
    tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

    "chat-v2/internal/domain"
)

// TestRedisMessageBus_SubscriptionCancellation verifies that a subscription can be cancelled
// and that the subscriber goroutine terminates gracefully.
func TestRedisMessageBus_SubscriptionCancellation(t *testing.T) {
    ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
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

    client := redis.NewClient(&redis.Options{Addr: addr})
    defer client.Close()

    hub := NewHub()
    go hub.Run()
    defer func() {
        hub.Stop()
        <-hub.Done()
    }()

    bus := NewRedisMessageBus(client)
    sub, err := bus.Subscribe(ctx, hub)
    if err != nil {
        t.Fatalf("subscribe: %v", err)
    }
    bus.Start(hub, sub)
    t.Cleanup(func() {
        sub.Cancel()
        <-sub.Done()
    })

    select {
    case <-sub.Ready():
    case <-sub.Done():
        t.Fatalf("subscription terminated: %v", sub.Err())
    case <-ctx.Done():
        t.Fatal("subscription readiness timeout")
    }

    sub.Cancel()

    select {
    case <-sub.Done():
    case <-ctx.Done():
        t.Fatal("subscriber goroutine did not terminate")
    }
}

// TestRedisMessageBus_PublishFailure verifies that publishing fails when the Redis client is not initialized or closed.
func TestRedisMessageBus_PublishFailure(t *testing.T) {
    ctx := context.Background()

    event := &domain.MessageEvent{
        Type:             "message",
        ID:               uuid.NewString(),
        SenderID:         uuid.New(),
        SenderUsername:   "testuser",
        ConversationID:   uuid.New(),
        ConversationType: domain.ConversationTypeDM,
        Content:          "Test message",
        CreatedAt:        time.Now(),
        ClientMsgID:      uuid.NewString(),
    }

    // Nil Redis client.
    bus := NewRedisMessageBus(nil)

    err := bus.Publish(ctx, event)
    if !errors.Is(err, ErrRedisClientNotInitialized) {
        t.Fatalf("expected ErrRedisClientNotInitialized, got %v", err)
    }

    // Closed Redis client.
    client := redis.NewClient(&redis.Options{
        Addr: "localhost:9999",
    })

    if err := client.Close(); err != nil {
        t.Fatalf("close redis client: %v", err)
    }

    bus = NewRedisMessageBus(client)

    err = bus.Publish(ctx, event)
    if !errors.Is(err, redis.ErrClosed) {
        t.Fatalf("expected redis.ErrClosed, got %v", err)
    }
}

// TestRedisMessageBus_SubscriptionFailureAtStartup verifies that a subscription fails gracefully when the Redis server is unreachable at startup.
func TestRedisMessageBus_SubscriptionFailureAtStartup(t *testing.T) {
    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

    client := redis.NewClient(&redis.Options{
        Addr: "localhost:9999",
    })
    defer client.Close()

    hub := NewHub()
    go hub.Run()
    defer func() {
        hub.Stop()
        <-hub.Done()
    }()

    bus := NewRedisMessageBus(client)
    sub, err := bus.Subscribe(ctx, hub)
    if err != nil {
        t.Fatalf("subscribe: %v", err)
    }
    bus.Start(hub, sub)

    select {
    case <-sub.Done():
        if sub.Err() == nil {
            t.Fatal("expected terminal error, got nil")
        }

    case <-ctx.Done():
        t.Fatal("subscriber did not terminate after connection failure")
    }

    select {
    case <-sub.Ready():
        t.Fatal("Ready closed despite initial subscription failure")
    default:
    }
}

// TestRedisMessageBus_SubscriptionFailureDuringOperation verifies that a subscription fails gracefully when the Redis server becomes unreachable during operation.
func TestRedisMessageBus_MalformedPayload(t *testing.T) {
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

    client := redis.NewClient(&redis.Options{Addr: addr})
    defer client.Close()

    hub := NewHub()

    eventCh := make(chan *domain.MessageEvent, 5)
    hub.broadcastHook = func(msg *domain.MessageEvent) {
        eventCh <- msg
    }

    go hub.Run()
    defer func() {
        hub.Stop()
        <-hub.Done()
    }()

    bus := NewRedisMessageBus(client)
    sub, err := bus.Subscribe(ctx, hub)
    if err != nil {
        t.Fatalf("subscribe: %v", err)
    }
    bus.Start(hub, sub)
    t.Cleanup(func() {
        sub.Cancel()
        <-sub.Done()
    })

    select {
    case <-sub.Ready():
    case <-sub.Done():
        t.Fatalf("subscription terminated: %v", sub.Err())
    case <-ctx.Done():
        t.Fatal("subscription readiness timeout")
    }

    event := &domain.MessageEvent{
        Type:             "message",
        ID:               uuid.NewString(),
        SenderID:         uuid.New(),
        SenderUsername:   "testuser",
        ConversationID:   uuid.New(),
        ConversationType: domain.ConversationTypeDM,
        Content:          "Valid message",
        CreatedAt:        time.Now(),
        ClientMsgID:      uuid.NewString(),
    }

    // First valid event.
    if err := NewRedisMessageBus(client).Publish(ctx, event); err != nil {
        t.Fatalf("publish valid event: %v", err)
    }

    received := receiveEvent(t, ctx, eventCh, "subscriber")
    if received.ID != event.ID {
        t.Fatalf("wrong event: got %s, want %s", received.ID, event.ID)
    }

    // Malformed JSON on the same channel.
    channel := "relay:" + string(event.ConversationType) + ":" +
        event.ConversationID.String()

    malformed := []byte(`{"type":"message","id":"bad","invalid_json":`)

    if err := client.Publish(ctx, channel, malformed).Err(); err != nil {
        t.Fatalf("publish malformed payload: %v", err)
    }

    // Second valid event proves the subscriber is still processing.
    event2 := *event
    event2.ID = uuid.NewString()
    event2.ClientMsgID = uuid.NewString()
    event2.Content = "Valid message after malformed payload"
    event2.CreatedAt = time.Now()

    if err := NewRedisMessageBus(client).Publish(ctx, &event2); err != nil {
        t.Fatalf("publish second event: %v", err)
    }

    received = receiveEvent(t, ctx, eventCh, "subscriber")
    if received.ID != event2.ID {
        t.Fatalf("wrong event after malformed payload: got %s, want %s",
            received.ID, event2.ID)
    }
}