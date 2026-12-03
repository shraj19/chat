package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"chat-v2/internal/domain"
)

var (
	ErrRedisClientNotInitialized = errors.New("redis client not initialized")
	ErrNilMessageEvent           = errors.New("message event is nil")
)

type LocalPublisher struct {
	hub *Hub
}

func NewLocalPublisher(hub *Hub) *LocalPublisher {
	return &LocalPublisher{hub: hub}
}

func (p *LocalPublisher) Publish(ctx context.Context, msg *domain.MessageEvent) (bool, error) {
	if msg == nil {
		return false, ErrNilMessageEvent
	}
	p.hub.Broadcast(msg)
	return true, nil // Delivered locally via hub.Broadcast
}

type RedisPublisher struct {
	client *goredis.Client
}

func NewRedisPublisher(client *goredis.Client) *RedisPublisher {
	return &RedisPublisher{client: client}
}

func (p *RedisPublisher) Publish(ctx context.Context, msg *domain.MessageEvent) (bool, error) {
	if p.client == nil {
		return false, ErrRedisClientNotInitialized
	}
	if msg == nil {
		return false, ErrNilMessageEvent
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		return false, err
	}
	channel := "relay:" + string(msg.ConversationType) + ":" + msg.ConversationID.String()
	n, err := p.client.Publish(ctx, channel, payload).Result()
	if err != nil {
		return false, err
	}
	// n is the number of subscribers that received the publication.
	_ = n
	return false, nil // Not delivered locally; Redis round-trip will deliver
}

// Subscribe starts a goroutine that listens for Redis pub/sub messages and
// broadcasts them to the Hub. go-redis v9 handles network reconnection and
// resubscription internally; this function confirms the initial subscription
// and recreates the PubSub if it is explicitly closed.
func (p *RedisPublisher) Subscribe(ctx context.Context, hub *Hub) error {
	if p.client == nil {
		return nil
	}
	go p.runSubscriber(ctx, hub)
	return nil
}

// runSubscriber manages a single subscription lifecycle. go-redis handles
// transient network failures internally; this loop only recreates the PubSub
// object when it has been explicitly closed.
func (p *RedisPublisher) runSubscriber(ctx context.Context, hub *Hub) {
	for {
		if ctx.Err() != nil {
			return
		}

		sub := p.client.PSubscribe(ctx, "relay:*")
		// Wait for subscription confirmation before consuming.
		confirmation, err := sub.Receive(ctx)
		if err != nil {
			sub.Close()
			if ctx.Err() != nil {
				return
			}
			// Brief backoff before retrying initialization.
			timer := time.NewTimer(time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			continue
		}
		// Validate confirmation is a psubscribe.
		if _, ok := confirmation.(*goredis.Subscription); !ok {
			sub.Close()
			continue
		}

		msgCh := sub.Channel()
		for {
			select {
			case <-ctx.Done():
				sub.Close()
				return
			case redisMsg, ok := <-msgCh:
				if !ok {
					// Channel closed; recreate subscription.
					sub.Close()
					goto nextAttempt
				}
				var msg domain.MessageEvent
				if json.Unmarshal([]byte(redisMsg.Payload), &msg) == nil {
					hub.Broadcast(&msg)
				}
			}
		}
	nextAttempt:
	}
}