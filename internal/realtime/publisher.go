package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	goredis "github.com/redis/go-redis/v9"

	"chat-v2/internal/domain"
)

var (
	ErrRedisClientNotInitialized                = errors.New("redis client not initialized")
	ErrUnexpectedRedisSubscriptionConfirmation  = errors.New("unexpected redis subscription confirmation")
	ErrNilMessageEvent                          = errors.New("message event is nil")
	ErrPubSubChannelClosed                      = errors.New("Redis pub/sub channel closed")
)

type LocalPublisher struct {
	hub *Hub
}

func NewLocalPublisher(hub *Hub) *LocalPublisher {
	return &LocalPublisher{hub: hub}
}

func (p *LocalPublisher) Publish(ctx context.Context, msg *domain.MessageEvent) error {
	if msg == nil {
		return ErrNilMessageEvent
	}
	p.hub.Broadcast(msg)
	return nil
}

type Subscription struct {
	ready     chan struct{}
	done      chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc

	mu        sync.RWMutex
	err       error
	startOnce sync.Once
}

func newSubscription(ctx context.Context, cancel context.CancelFunc) *Subscription {
	return &Subscription{
		ready:  make(chan struct{}),
		done:   make(chan struct{}),
		ctx:    ctx,
		cancel: cancel,
	}
}

// markReady closes the ready channel to signal that the subscription is ready to receive messages.
// This method should be called once the subscription has been successfully established.
func (s *Subscription) markReady() {
	close(s.ready)
}

func (s *Subscription) Ready() <-chan struct{} {
	return s.ready
}

func (s *Subscription) Done() <-chan struct{} {
	return s.done
}

func (s *Subscription) Err() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.err
}

func (s *Subscription) setError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

func (s *Subscription) Cancel() {
	if s.cancel != nil {
		s.cancel()
	}
}

type RedisMessageBus struct {
	client *goredis.Client
}

func NewRedisMessageBus(client *goredis.Client) *RedisMessageBus {
	return &RedisMessageBus{
		client: client,
	}
}

func (b *RedisMessageBus) Publish(ctx context.Context, msg *domain.MessageEvent) error {
	if b.client == nil {
		return ErrRedisClientNotInitialized
	}
	if msg == nil {
		return ErrNilMessageEvent
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}

	channel := "relay:" + string(msg.ConversationType) + ":" + msg.ConversationID.String()
	if err := b.client.Publish(ctx, channel, payload).Err(); err != nil {
		return err
	}
	return nil
}

// Subscribe creates a new subscription to the Redis message bus for the given hub.
// It returns a Subscription object that can be used to manage the subscription lifecycle.
func (b *RedisMessageBus) Subscribe(
	parentCtx context.Context,
	hub *Hub,
) (*Subscription, error) {
	if b.client == nil {
		return nil, ErrRedisClientNotInitialized
	}

	ctx, cancel := context.WithCancel(parentCtx)
	sub := newSubscription(ctx, cancel)

	return sub, nil
}

// Start launches the subscriber goroutine. It is safe to call multiple times;
// only the first call will start the goroutine.
func (b *RedisMessageBus) Start(hub *Hub, sub *Subscription) {
	sub.startOnce.Do(func() {
		go b.runSubscriber(sub.ctx, hub, sub)
	})
}

// runSubscriber handles the subscription to Redis and broadcasts messages to the hub.
func (b *RedisMessageBus) runSubscriber(
	ctx context.Context,
	hub *Hub,
	sub *Subscription,
) {
	// Ensure that the done channel is closed when the function exits
	defer close(sub.done)

	redisSub := b.client.PSubscribe(ctx, "relay:*")
	defer redisSub.Close()

	// Wait for the subscription confirmation from Redis
	confirmation, err := redisSub.Receive(ctx)

	if err != nil {
		// If the error is not due to context cancellation, set the error in the subscription
		if ctx.Err() == nil {
			sub.setError(err)
		}
		return
	}

	if _, ok := confirmation.(*goredis.Subscription); !ok {
		sub.setError(ErrUnexpectedRedisSubscriptionConfirmation)
		return
	}

	// Mark the subscription as ready after receiving the confirmation
	sub.markReady()

	// Start receiving messages from Redis
	for {
		select {
			// Received a context cancellation signal, exit the loop
			case <-ctx.Done():
				return

			// Received a message from Redis
			case redisMsg, ok := <-redisSub.Channel():
				if !ok {
					if ctx.Err() == nil {
						sub.setError(ErrPubSubChannelClosed)
					}
					return
				}

				var msg domain.MessageEvent
				if err := json.Unmarshal([]byte(redisMsg.Payload), &msg); err != nil {
					continue // Skip this message if unmarshalling fails
				}

				hub.Broadcast(&msg)
		}
	}
}