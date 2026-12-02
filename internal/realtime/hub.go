package realtime

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain"
	"chat-v2/internal/metrics"
	"chat-v2/internal/pkg/logger"
)

// ChannelKey uniquely identifies a real-time subscription target by channel type and ID.
type ChannelKey struct {
	Type domain.ConversationType
	ID   uuid.UUID
}

// Hub manages all websocket connections and routes messages to the appropriate clients.
type Hub struct {
	clients                 map[*Client]struct{}
	conversationSubscribers map[ChannelKey]map[*Client]struct{}
	clientSubscriptions     map[*Client]map[ChannelKey]struct{}

	register    chan *Client
	unregister  chan *Client
	subscribe   chan subscriptionRequest
	unsubscribe chan subscriptionRequest
	broadcast   chan broadcastRequest

	stop chan struct{}
	done chan struct{}
	once sync.Once

	idleTimeout      time.Duration
	checkIdleClients chan struct{}

	// Test hook: called before broadcasting to allow interception
	broadcastHook func(*domain.MessageEvent)
}

type subscriptionRequest struct {
	client *Client
	key    ChannelKey
	done   chan struct{}
}

type broadcastRequest struct {
	message []byte
	key     ChannelKey
}

func NewHub() *Hub {
	return &Hub{
		clients:                 make(map[*Client]struct{}),
		conversationSubscribers: make(map[ChannelKey]map[*Client]struct{}),
		clientSubscriptions:     make(map[*Client]map[ChannelKey]struct{}),
		register:                make(chan *Client),
		unregister:              make(chan *Client),
		subscribe:               make(chan subscriptionRequest),
		unsubscribe:             make(chan subscriptionRequest),
		broadcast:               make(chan broadcastRequest),
		stop:                    make(chan struct{}),
		done:                    make(chan struct{}),
		checkIdleClients:        make(chan struct{}),
		idleTimeout:             5 * time.Minute,
	}
}

// Run starts the main event loop for the Hub.
func (h *Hub) Run() {
	defer close(h.done)

	for {
		select {
		case client := <-h.register:
			h.clients[client] = struct{}{}

		case client := <-h.unregister:
			h.handleUnregister(client)

		case req := <-h.subscribe:
			h.handleSubscribe(req)

		case req := <-h.unsubscribe:
			h.handleUnsubscribe(req)

		case req := <-h.broadcast:
			h.handleBroadcast(req)

		case <-h.checkIdleClients:
			now := time.Now()
			for client := range h.clients {
				if now.Sub(client.LastActive()) > h.idleTimeout {
					h.handleUnregister(client)
				}
			}

		case <-h.stop:
			for client := range h.clients {
				h.handleUnregister(client)
			}
			return
		}
	}
}

// handleUnregister removes a client from the Hub, unsubscribes it from all channels,
// and signals it to close (via client.Close()).
func (h *Hub) handleUnregister(client *Client) {
	if _, ok := h.clients[client]; !ok {
		return
	}

	if subs, ok := h.clientSubscriptions[client]; ok {
		for key := range subs {
			if clients, ok := h.conversationSubscribers[key]; ok {
				delete(clients, client)
				if len(clients) == 0 {
					delete(h.conversationSubscribers, key)
				}
			}
		}
		delete(h.clientSubscriptions, client)
	}

	delete(h.clients, client)

	// Close the client, which signals shutdown and cleans up resources.
	// Do not close client.send directly to avoid send-on-closed-channel race.
	client.Close()
}

// handleSubscribe adds a client to the list of subscribers for a specific channel.
func (h *Hub) handleSubscribe(req subscriptionRequest) {
	if _, ok := h.clients[req.client]; !ok {
		h.clients[req.client] = struct{}{}
	}

	if _, ok := h.conversationSubscribers[req.key]; !ok {
		h.conversationSubscribers[req.key] = make(map[*Client]struct{})
	}
	h.conversationSubscribers[req.key][req.client] = struct{}{}

	if _, ok := h.clientSubscriptions[req.client]; !ok {
		h.clientSubscriptions[req.client] = make(map[ChannelKey]struct{})
	}
	h.clientSubscriptions[req.client][req.key] = struct{}{}

	req.done <- struct{}{}

	ack := map[string]string{
		"type":              "subscribe_ack",
		"conversation_id":   req.key.ID.String(),
		"conversation_type": string(req.key.Type),
	}
	if b, err := json.Marshal(ack); err == nil {
		req.client.SendMessage(b)
	}
}

// handleUnsubscribe removes a client from the list of subscribers for a specific channel.
func (h *Hub) handleUnsubscribe(req subscriptionRequest) {
	if clients, ok := h.conversationSubscribers[req.key]; ok {
		delete(clients, req.client)
		if len(clients) == 0 {
			delete(h.conversationSubscribers, req.key)
		}
	}

	if subs, ok := h.clientSubscriptions[req.client]; ok {
		delete(subs, req.key)
		if len(subs) == 0 {
			delete(h.clientSubscriptions, req.client)
		}
	}

	req.done <- struct{}{}

	ack := map[string]string{
		"type":              "unsubscribe_ack",
		"conversation_id":   req.key.ID.String(),
		"conversation_type": string(req.key.Type),
	}
	if b, err := json.Marshal(ack); err == nil {
		req.client.SendMessage(b)
	}
}

// handleBroadcast sends a message to all clients subscribed to a specific channel.
func (h *Hub) handleBroadcast(req broadcastRequest) {
	clients, ok := h.conversationSubscribers[req.key]
	if !ok {
		return
	}

	for client := range clients {
		select {
		case client.send <- req.message:
		default:
			logger.Warn("Client send buffer full", "user_id", client.userID)
			metrics.WSMessagesDroppedTotal.Inc()
			h.handleUnregister(client)
		}
	}
}

// Broadcast sends a message event to all clients subscribed to its target channel.
// Returns immediately if the Hub is shutting down.
func (h *Hub) Broadcast(msg *domain.MessageEvent) {
	if h == nil || msg == nil {
		return
	}

	// Test hook for intercepting broadcasts
	if h.broadcastHook != nil {
		h.broadcastHook(msg)
	}

	payload, err := json.Marshal(msg)
	if err != nil {
		logger.Error("Failed to marshal message", "error", err)
		return
	}

	select {
	case h.broadcast <- broadcastRequest{
		message: payload,
		key: ChannelKey{
			Type: msg.ConversationType,
			ID:   msg.ConversationID,
		},
	}:
	case <-h.stop:
		// Hub is shutting down, don't attempt to broadcast.
	}
}

// Subscribe adds a client to the list of subscribers for a specific channel.
// Returns immediately if the Hub is shutting down.
func (h *Hub) Subscribe(client *Client, convType domain.ConversationType, targetID uuid.UUID) {
	done := make(chan struct{})
	select {
	case h.subscribe <- subscriptionRequest{
		client: client,
		key:    ChannelKey{Type: convType, ID: targetID},
		done:   done,
	}:
		<-done
	case <-h.stop:
		// Hub is shutting down.
	}
}

// Unsubscribe removes a client from the list of subscribers for a specific channel.
// Returns immediately if the Hub is shutting down.
func (h *Hub) Unsubscribe(client *Client, convType domain.ConversationType, targetID uuid.UUID) {
	done := make(chan struct{})
	select {
	case h.unsubscribe <- subscriptionRequest{
		client: client,
		key:    ChannelKey{Type: convType, ID: targetID},
		done:   done,
	}:
		<-done
	case <-h.stop:
		// Hub is shutting down.
	}
}

// Register adds a client to the Hub, allowing it to receive messages.
// Returns immediately if the Hub is shutting down.
func (h *Hub) Register(client *Client) {
	select {
	case h.register <- client:
	case <-h.stop:
		// Hub is shutting down, close the client.
		client.Close()
	}
}

// Unregister removes a client from the Hub, stopping it from receiving messages.
// Returns immediately if the Hub is shutting down.
func (h *Hub) Unregister(client *Client) {
	select {
	case h.unregister <- client:
	case <-h.stop:
		// Hub is shutting down, ensure the client is closed.
		client.Close()
	}
}

// Stop signals the Hub to stop processing new requests and to clean up the resources.
func (h *Hub) Stop() {
	h.once.Do(func() { close(h.stop) })
}

// Done returns a channel that is closed when the Hub has finished processing all requests.
func (h *Hub) Done() <-chan struct{} { return h.done }

// StartIdleChecker starts a goroutine that periodically checks for idle clients.
func (h *Hub) StartIdleChecker(idleTimeout, checkInterval time.Duration) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	h.idleTimeout = idleTimeout

	for {
		select {
		case <-ticker.C:
			h.checkIdleClients <- struct{}{}
		case <-h.stop:
			return
		}
	}
}
