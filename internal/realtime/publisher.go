package realtime

import (
	"context"
	"encoding/json"

	goredis "github.com/redis/go-redis/v9"

	"chat-v2/internal/domain"
)

type LocalPublisher struct {
	hub *Hub
}

func NewLocalPublisher(hub *Hub) *LocalPublisher {
	return &LocalPublisher{hub: hub}
}

func (p *LocalPublisher) Publish(ctx context.Context, msg *domain.MessageEvent) (bool, error) {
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
	if p.client == nil || msg == nil {
		return false, nil
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		return false, err
	}
	channel := "relay:" + string(msg.ConversationType) + ":" + msg.ConversationID.String()
	return false, p.client.Publish(ctx, channel, payload).Err() // Not delivered locally; Redis round-trip will deliver
}

// Subscribe starts a goroutine that listens for Redis pub/sub messages and broadcasts them to the Hub.
// The returned context can be cancelled to stop the subscriber goroutine cleanly.
func (p *RedisPublisher) Subscribe(ctx context.Context, hub *Hub) error {
	if p.client == nil {
		return nil
	}

	sub := p.client.PSubscribe(ctx, "relay:*")
	go func() {
		defer sub.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case redisMsg, ok := <-sub.Channel():
				if !ok {
					return
				}
				var msg domain.MessageEvent
				if json.Unmarshal([]byte(redisMsg.Payload), &msg) == nil {
					hub.Broadcast(&msg)
				}
			}
		}
	}()
	return nil
}
