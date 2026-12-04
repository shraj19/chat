package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"chat-v2/internal/auth"
	"chat-v2/internal/constants"
	"chat-v2/internal/dm"
	"chat-v2/internal/domain"
	"chat-v2/internal/group"
	"chat-v2/internal/message"
	"chat-v2/internal/metrics"
	"chat-v2/internal/pkg/logger"
	"chat-v2/internal/storage/redis"
	"chat-v2/internal/user"
)

const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = (pongWait * 9) / 10
	maxMsgSize = 4 * 1024
)

var (
	newline = []byte{'\n'}
	space   = []byte{' '}
)

// Handler manages websocket connections and message routing.
type Handler struct {
	hub        *Hub
	userRepo   *user.Repository
	dmRepo     *dm.Repository
	groupRepo  *group.Repository
	msgService *message.CachedService
	presence   *redis.PresenceStore
	publisher  domain.EventPublisher
	upgrader   websocket.Upgrader
}

// NewHandler creates a new Handler instance with the provided dependencies.
func NewHandler(
	hub *Hub,
	userRepo *user.Repository,
	dmRepo *dm.Repository,
	groupRepo *group.Repository,
	msgService *message.CachedService,
	presence *redis.PresenceStore,
	publisher domain.EventPublisher,
	allowedOrigins []string,
) *Handler {
	return &Handler{
		hub:        hub,
		userRepo:   userRepo,
		dmRepo:     dmRepo,
		groupRepo:  groupRepo,
		msgService: msgService,
		presence:   presence,
		publisher:  publisher,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				return isAllowedOrigin(origin, allowedOrigins)
			},
		},
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.MustUserID(w, r)
	if !ok {
		return
	}

	user, err := h.userRepo.GetByID(r.Context(), userID)
	if err != nil {
		logger.Error("Failed to fetch user for WebSocket connection", "error", err, "user_id", userID)
		http.Error(w, "Failed to fetch user", http.StatusInternalServerError)
		return
	}
	username := user.Username

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		logger.Error("WebSocket upgrade failed", "error", err, "user_id", userID)
		return
	}

	client := NewClient(conn, userID, username)

	logger.Info("WebSocket connection established",
		"session_id", client.SessionID(),
		"user_id", userID,
		"username", username,
	)

	// Increment the active WebSocket connections metric when a new client connects.
	metrics.WSConnectionsActive.Inc()

	// We can't defer the decrement here because we want to ensure it happens when
	// the client disconnects, not when this function exits.
	// decrement is in client.Close() which is called in readPump and writePump when the connection is closed.
	// also it is idempotent to handle multiple calls to Close() gracefully.

	h.hub.Register(client)
	go h.writePump(client)
	go h.readPump(client)
}

// writePump handles outgoing messages to the client, including ping messages to keep the connection alive.
func (h *Handler) writePump(client *Client) {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		client.Close()
	}()

	for {
		select {
		case msg, ok := <-client.Send():
			clientConn := client.Conn()

			// If a write operation takes longer than writeWait, the connection is closed to prevent hanging.
			clientConn.SetWriteDeadline(time.Now().Add(writeWait))

			if !ok {
				// The channel is closed, so we send a close message to the client and exit.
				clientConn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := clientConn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(msg)

			// Add queued chat messages to the current websocket message.
			n := len(client.send)
			for range n {
				w.Write(newline)
				w.Write(<-client.send)
			}

			if err := w.Close(); err != nil {
				return
			}

			// Count all messages flushed in this frame (the first plus any batched).
			metrics.WSMessagesTotal.WithLabelValues("outbound").Add(float64(n + 1))

			// Update the last active timestamp for the client after sending a message.
			client.UpdateLastActive()

		case <-ticker.C:
			// Send a ping message to the client to keep the connection alive.
			client.Conn().SetWriteDeadline(time.Now().Add(writeWait))
			if err := client.Conn().WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// readPump handles incoming messages from the client.
func (h *Handler) readPump(client *Client) {
	// Create a connection-scoped context that cancels when the client disconnects.
	connCtx, cancelConn := context.WithCancel(context.Background())
	defer func() {
		cancelConn()
		// any exit from readPump should unregister the client and close the connection
		h.hub.Unregister(client)
		client.Close()
	}()

	if h.presence != nil {
		go h.presence.Update(connCtx, client.UserID())
	}

	client.Conn().SetReadLimit(maxMsgSize)
	client.Conn().SetReadDeadline(time.Now().Add(pongWait))
	client.Conn().SetPongHandler(func(string) error {
		client.Conn().SetReadDeadline(time.Now().Add(pongWait))
		// Update the last active timestamp for the client when a pong is received.
		client.UpdateLastActive()
		if h.presence != nil {
			go h.presence.Update(connCtx, client.UserID())
		}
		return nil
	})

	for {
		_, data, err := client.Conn().ReadMessage()
		// errors from ReadMessage indicate that the connection has been closed or an error occurred,
		// so we exit the loop and close the connection.
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				logger.Error("Unexpected WebSocket close error",
					"error", err,
					"session_id", client.SessionID(),
					"user_id", client.UserID(),
				)
			}
			return
		}

		// Count every frame received off the wire (before the rate-limit gate,
		// so rejected/abusive traffic stays visible in inbound throughput).
		metrics.WSMessagesTotal.WithLabelValues("inbound").Inc()

		if !client.AllowMessage() {
			metrics.RateLimitHitsTotal.WithLabelValues("ws").Inc()
			errMsg, _ := json.Marshal(map[string]string{"type": "error", "message": "Rate limit exceeded"})
			client.SendMessage(errMsg)
			continue
		}

		client.UpdateLastActive()
		h.handleMessage(connCtx, client, data)
	}
}

// incomingMessage represents the structure of messages received from clients over the websocket connection.
type incomingMessage struct {
	Type             string                  `json:"type"`
	ConversationID   uuid.UUID               `json:"conversation_id"`
	ConversationType domain.ConversationType `json:"conversation_type"`
	Content          string                  `json:"content"`
	ClientMsgID      string                  `json:"client_id"` // Client-provided ID for deduplication
}

// handleMessage processes incoming messages based on their type and performs the appropriate actions.
func (h *Handler) handleMessage(ctx context.Context, client *Client, data []byte) {
	var msg incomingMessage
	if err := json.Unmarshal(data, &msg); err != nil || msg.ConversationID == uuid.Nil || !msg.ConversationType.IsValid() {
		return
	}

	// Time how long we take to handle this frame, labeled by type. Only valid,
	// processed frames are observed (malformed ones returned above).
	start := time.Now()
	defer func() {
		metrics.WSMessageProcessingDuration.WithLabelValues(msg.Type).Observe(time.Since(start).Seconds())
	}()

	switch msg.Type {
	case "message":
		if strings.TrimSpace(msg.Content) == "" || len(msg.Content) > constants.MaxMessageLength || h.msgService == nil {
			return
		}
		if msg.ClientMsgID == "" {
			errMsg, _ := json.Marshal(map[string]string{
				"type":      "error",
				"client_id": msg.ClientMsgID,
				"error":     "client_id is required",
			})
			client.SendMessage(errMsg)
			return
		}

		event, err := h.msgService.Send(
			ctx,
			client.UserID(),
			msg.ConversationID,
			msg.ConversationType,
			msg.Content,
			client.Username(),
			msg.ClientMsgID,
		)
		if err != nil {
			switch {
			case errors.Is(err, message.ErrHashMismatch):
				errMsg, _ := json.Marshal(map[string]string{
					"type":      "error",
					"client_id": msg.ClientMsgID,
					"error":     "client_id reused with different payload",
				})
				client.SendMessage(errMsg)
			case errors.Is(err, message.ErrNotParticipant):
				errMsg, _ := json.Marshal(map[string]string{
					"type":      "error",
					"client_id": msg.ClientMsgID,
					"error":     "not authorized to send to this conversation",
				})
				client.SendMessage(errMsg)
			case errors.Is(err, message.ErrInvalidMessage), errors.Is(err, message.ErrInvalidTarget):
				errMsg, _ := json.Marshal(map[string]string{
					"type":      "error",
					"client_id": msg.ClientMsgID,
					"error":     err.Error(),
				})
				client.SendMessage(errMsg)
			default:
				logger.Error("Failed to send message",
					"error", err,
					"session_id", client.SessionID(),
					"user_id", client.UserID(),
					"conversation_id", msg.ConversationID,
					"conversation_type", msg.ConversationType,
				)
				errMsg, _ := json.Marshal(map[string]string{
					"type":      "error",
					"client_id": msg.ClientMsgID,
					"error":     "failed to send message",
				})
				client.SendMessage(errMsg)
			}
			return
		}

		// On successful send or idempotent duplicate, echo the event back to the sender.
		// The publisher handles cross-instance delivery; local echo is always done here
		// since the sender is connected to this instance.
		if event != nil {
			if err := h.publisher.Publish(ctx, event); err != nil {
				logger.Error("Failed to publish message event", "error", err, "event_id", event.ID)
			}
			resp, _ := json.Marshal(map[string]any{
				"type":              "message",
				"id":                event.ID,
				"sender_id":         event.SenderID,
				"sender_username":   event.SenderUsername,
				"conversation_id":   event.ConversationID,
				"conversation_type": event.ConversationType,
				"content":           event.Content,
				"created_at":        event.CreatedAt,
				"client_id":         event.ClientMsgID,
			})
			client.SendMessage(resp)
		}

	case "subscribe":
		if h.isAuthorized(ctx, msg.ConversationType, msg.ConversationID, client.UserID()) {
			h.hub.Subscribe(client, msg.ConversationType, msg.ConversationID)
		} else {
			errMsg, _ := json.Marshal(map[string]string{"type": "error", "message": "not authorized to subscribe"})
			client.SendMessage(errMsg)
		}

	case "unsubscribe":
		h.hub.Unsubscribe(client, msg.ConversationType, msg.ConversationID)
	}
}

func (h *Handler) isAuthorized(ctx context.Context, convType domain.ConversationType, targetID, userID uuid.UUID) bool {
	switch convType {
	case domain.ConversationTypeDM:
		if h.dmRepo == nil {
			return false
		}
		ok, err := h.dmRepo.IsParticipant(ctx, targetID, userID)
		return err == nil && ok
	case domain.ConversationTypeGroup:
		if h.groupRepo == nil {
			return false
		}
		ok, err := h.groupRepo.IsMember(ctx, targetID, userID)
		return err == nil && ok
	default:
		return false
	}
}

// isAllowedOrigin reports whether the request Origin header is permitted for a
// WebSocket upgrade.
//
// Origins are parsed as URLs and compared by scheme+host (host includes port)
// against the explicitly allowed list. The "*" wildcard is intentionally NOT
// honored here: browsers attach credentials (cookies) to the WebSocket
// handshake, so a wildcard would expose authenticated sessions to any site.
//
// When no origins are configured, only loopback (localhost / 127.0.0.1) is
// allowed, matched exactly on host (not by string prefix) to avoid
// "http://localhost.evil.com" style bypasses.
func isAllowedOrigin(origin string, allowed []string) bool {
	origin = strings.TrimSpace(origin)
	// Reject empty and the opaque "null" origin (sandboxed iframes / file://).
	if origin == "" || strings.EqualFold(origin, "null") {
		return false
	}

	originURL, err := url.Parse(origin)
	if err != nil || originURL.Host == "" {
		return false
	}
	if originURL.Scheme != "http" && originURL.Scheme != "https" {
		return false
	}

	// Default (no explicit config): allow loopback only, matched exactly.
	if len(allowed) == 0 {
		host := strings.ToLower(originURL.Host)
		return host == "localhost" || host == "127.0.0.1" ||
			strings.HasPrefix(host, "localhost:") ||
			strings.HasPrefix(host, "127.0.0.1:")
	}

	for _, allowedOrigin := range allowed {
		allowedOrigin = strings.TrimSpace(allowedOrigin)
		if allowedOrigin == "" {
			continue
		}
		allowedOriginURL, err := url.Parse(allowedOrigin)
		if err != nil || allowedOriginURL.Host == "" {
			continue
		}
		// Only allow exact matches on scheme + host (host includes port).
		// This prevents prefix-matching bypasses like "http://localhost.evil.com".
		if strings.EqualFold(originURL.Scheme, allowedOriginURL.Scheme) && strings.EqualFold(originURL.Host, allowedOriginURL.Host) {
			return true
		}
	}
	return false
}
