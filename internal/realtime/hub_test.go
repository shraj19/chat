package realtime

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain"
)

func TestConcurrentSubscribeUnsubscribeDisconnect(t *testing.T) {
	hub := NewHub()
	go hub.Run()
	defer func() {
		hub.Stop()
		<-hub.Done()
	}()

	const numClients = 10
	const numOperations = 50

	clients := make([]*Client, numClients)
	for i := range clients {
		clients[i] = NewClient(nil, uuid.New(), "user")
	}

	var wg sync.WaitGroup

	// Concurrently register clients.
	for i := range clients {
		wg.Add(1)
		go func(c *Client) {
			defer wg.Done()
			hub.Register(c)
		}(clients[i])
	}
	wg.Wait()

	// Give the hub time to process registrations.
	time.Sleep(10 * time.Millisecond)

	// Concurrently subscribe/unsubscribe.
	for range numOperations {
		for j := range clients {
			wg.Add(1)
			go func(c *Client, idx int) {
				defer wg.Done()
				convType := domain.ConversationTypeDM
				convID := uuid.New()
				if idx%2 == 0 {
					hub.Subscribe(c, convType, convID)
				} else {
					hub.Unsubscribe(c, convType, convID)
				}
			}(clients[j], j)
		}
	}
	wg.Wait()

	// Concurrently unregister clients.
	for i := range clients {
		wg.Add(1)
		go func(c *Client) {
			defer wg.Done()
			hub.Unregister(c)
		}(clients[i])
	}
	wg.Wait()

	// Unregister blocks until the Hub processes the request, so the health
	// snapshot must show a fully drained hub.
	stats := hub.Stats()
	if stats.ActiveConnections != 0 {
		t.Errorf("expected 0 active connections, got %d", stats.ActiveConnections)
	}
	if stats.ActiveChannels != 0 {
		t.Errorf("expected 0 active channels, got %d", stats.ActiveChannels)
	}
	if stats.TotalSubscriptions != 0 {
		t.Errorf("expected 0 total subscriptions, got %d", stats.TotalSubscriptions)
	}
}

func TestConcurrentBroadcastDuringSubscribe(t *testing.T) {
	hub := NewHub()
	go hub.Run()
	defer func() {
		hub.Stop()
		<-hub.Done()
	}()

	const numClients = 5
	clients := make([]*Client, numClients)
	for i := range clients {
		clients[i] = NewClient(nil, uuid.New(), "user")
		hub.Register(clients[i])
	}

	time.Sleep(10 * time.Millisecond)

	convType := domain.ConversationTypeDM
	convID := uuid.New()

	var wg sync.WaitGroup

	// Concurrently subscribe clients.
	for i := range clients {
		wg.Add(1)
		go func(c *Client) {
			defer wg.Done()
			hub.Subscribe(c, convType, convID)
		}(clients[i])
	}

	// Concurrently broadcast messages.
	for range 20 {
		wg.Go(func() {
			hub.Broadcast(&domain.MessageEvent{
				Type:             "message",
				ID:               uuid.NewString(),
				SenderID:         uuid.New(),
				ConversationID:   convID,
				ConversationType: convType,
				Content:          "test",
				CreatedAt:        time.Now(),
			})
		})
	}

	wg.Wait()

	// Give the hub time to process.
	time.Sleep(50 * time.Millisecond)

	// Verify no panic occurred (test would fail if it did).
}