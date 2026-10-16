// Package conversation provides functionality for managing conversations.
package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	"chat-v2/internal/domain/ent"
	"chat-v2/internal/domain/ent/conversation"
	"chat-v2/internal/middleware"
	"chat-v2/internal/pkg/httpx"
	"chat-v2/internal/pkg/logger"
	"chat-v2/internal/storage/redis"
)

// Handler handles HTTP requests related to conversations.
type Handler struct {
	conversationStore ConversationStore
	userGetter        UserGetter
	presenceTracker   PresenceTracker
	participantCache  ParticipantCacheWriter
}

// ConversationStore defines the data access methods needed by the conversation handler.
type ConversationStore interface {
	GetByID(ctx context.Context, id uuid.UUID) (*ent.Conversation, error)
	GetByCanonicalName(ctx context.Context, canonicalName string) (*ent.Conversation, error)
	GetByUserIDWithDisplay(ctx context.Context, userID uuid.UUID) ([]*ConversationWithDisplay, error)
	CreateWithParticipants(ctx context.Context, convType, title, displayName, canonicalName string, usernames []string) (*ent.Conversation, error)
	AddParticipant(ctx context.Context, conversationID, userID uuid.UUID) error
	RemoveParticipant(ctx context.Context, conversationID, userID uuid.UUID) error
	IsParticipant(ctx context.Context, conversationID, userID uuid.UUID) (bool, error)
	GetParticipants(ctx context.Context, conversationID uuid.UUID) ([]uuid.UUID, error)
	GetFriends(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
}

// UserGetter provides user lookup by ID.
type UserGetter interface {
	GetByID(ctx context.Context, id uuid.UUID) (*ent.User, error)
}

// PresenceTracker tracks user online/offline status.
type PresenceTracker interface {
	GetBulk(ctx context.Context, userIDs []uuid.UUID) (redis.PresenceInfo, error)
}

// ParticipantCacheWriter provides cached participant management.
type ParticipantCacheWriter interface {
	IsParticipant(ctx context.Context, conversationID, userID uuid.UUID) (bool, error)
	Add(ctx context.Context, conversationID, userID uuid.UUID)
	Remove(ctx context.Context, conversationID, userID uuid.UUID)
}

// NewHandler creates a new Handler for conversation-related HTTP requests.
func NewHandler(conversationStore ConversationStore, userGetter UserGetter, presenceTracker PresenceTracker, participantCache ParticipantCacheWriter) *Handler {
	return &Handler{
		conversationStore: conversationStore,
		userGetter:        userGetter,
		presenceTracker:   presenceTracker,
		participantCache:  participantCache,
	}
}

// Create handles the creation of a new conversation.
func (h *Handler) Create() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			httpx.WriteError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}

		var req struct {
			Type                 string   `json:"type"`
			Title                string   `json:"title"`
			DisplayName          string   `json:"display_name"`
			ParticipantUsernames []string `json:"participant_usernames"`
		}

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "Invalid request body")
			return
		}

		if req.Type == "" {
			req.Type = "group"
		}

		if req.Type == "group" && strings.TrimSpace(req.Title) == "" {
			httpx.WriteError(w, http.StatusBadRequest, "Title is required for group conversations")
			return
		}

		currentUser, err := h.userGetter.GetByID(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to get user")
			return
		}

		// Dedupe usernames
		usernameSet := make(map[string]string)
		var usernameOrder []string
		for _, u := range req.ParticipantUsernames {
			clean := strings.TrimSpace(u)
			if clean == "" {
				continue
			}
			key := strings.ToLower(clean)
			if _, exists := usernameSet[key]; !exists {
				usernameSet[key] = clean
				usernameOrder = append(usernameOrder, clean)
			}
		}

		// Add current user
		key := strings.ToLower(currentUser.Username)
		if _, exists := usernameSet[key]; !exists {
			usernameOrder = append(usernameOrder, currentUser.Username)
		}

		if req.Type == "private" && len(usernameOrder) != 2 {
			httpx.WriteError(w, http.StatusBadRequest, "Private conversations must have exactly 2 participants")
			return
		}

		var canonicalName string
		displayName := req.DisplayName

		if req.Type == "private" {
			names := make([]string, len(usernameOrder))
			for i, u := range usernameOrder {
				names[i] = strings.ToLower(u)
			}
			if names[0] > names[1] {
				names[0], names[1] = names[1], names[0]
			}
			canonicalName = names[0] + ":" + names[1]

			if displayName == "" {
				for _, u := range usernameOrder {
					if !strings.EqualFold(u, currentUser.Username) {
						displayName = u
						break
					}
				}
			}

			// Check if exists
			if existing, err := h.conversationStore.GetByCanonicalName(r.Context(), canonicalName); err == nil && existing != nil {
				httpx.WriteJSON(w, http.StatusOK, map[string]any{"conversation": existing, "created": false})
				return
			}
		}

		conv, err := h.conversationStore.CreateWithParticipants(r.Context(), req.Type, req.Title, displayName, canonicalName, usernameOrder)
		if err != nil {
			// Handle the case where the conversation already exists due to a race
			if errors.Is(err, ErrConversationExists) && canonicalName != "" {
				if existing, _ := h.conversationStore.GetByCanonicalName(r.Context(), canonicalName); existing != nil {
					// Return the existing conversation instead of creating a new one
					// Return 200 Ok with the existing conversation
					httpx.WriteJSON(w, http.StatusOK, map[string]any{"conversation": existing, "created": false})
					return
				}
			}
		logger.Error("Failed to create conversation",
			"error", err,
			"request_id", middleware.GetRequestID(r.Context()),
			"user_id", userID,
			"type", req.Type,
		)
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to create conversation")
			return
		}

		httpx.WriteJSON(w, http.StatusCreated, map[string]any{"conversation": conv, "created": true})
	})
}

// List handles listing conversations for the authenticated user.
func (h *Handler) List() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			httpx.WriteError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}

		convs, err := h.conversationStore.GetByUserIDWithDisplay(r.Context(), userID)
		if err != nil {
			logger.Error("Failed to list conversations",
				"error", err,
				"request_id", middleware.GetRequestID(r.Context()),
				"user_id", userID,
			)
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to list conversations")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{"conversations": convs})
	})
}

// Join handles adding the authenticated user to a conversation.
func (h *Handler) Join() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			httpx.WriteError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}

		convID, err := extractConversationID(r)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}

		conv, err := h.conversationStore.GetByID(r.Context(), convID)
		if err != nil {
			httpx.WriteError(w, http.StatusNotFound, "Conversation not found")
			return
		}

		if conv.Type == conversation.TypePrivate {
			httpx.WriteError(w, http.StatusForbidden, "Cannot join private conversations")
			return
		}

		if err := h.conversationStore.AddParticipant(r.Context(), convID, userID); err != nil {
			logger.Error("Failed to join conversation",
				"error", err,
				"request_id", middleware.GetRequestID(r.Context()),
				"user_id", userID,
				"conversation_id", convID,
			)
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to join conversation")
			return
		}

		h.participantCache.Add(r.Context(), convID, userID)

		httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "Joined conversation"})
	})
}

// Leave handles removing the authenticated user from a conversation.
func (h *Handler) Leave() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			httpx.WriteError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}

		convID, err := extractConversationID(r)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}

		conv, err := h.conversationStore.GetByID(r.Context(), convID)
		if err != nil {
			httpx.WriteError(w, http.StatusNotFound, "Conversation not found")
			return
		}

		if conv.Type == conversation.TypePrivate {
			httpx.WriteError(w, http.StatusForbidden, "Cannot leave private conversations")
			return
		}

		if err := h.conversationStore.RemoveParticipant(r.Context(), convID, userID); err != nil {
			logger.Error("Failed to leave conversation",
				"error", err,
				"request_id", middleware.GetRequestID(r.Context()),
				"user_id", userID,
				"conversation_id", convID,
			)
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to leave conversation")
			return
		}

		h.participantCache.Remove(r.Context(), convID, userID)

		httpx.WriteJSON(w, http.StatusOK, map[string]string{"message": "Left conversation"})
	})
}

// Members handles listing members of a conversation.
func (h *Handler) Members() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			httpx.WriteError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}

		convID, err := extractConversationID(r)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}

		isParticipant, err := h.conversationStore.IsParticipant(r.Context(), convID, userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to check membership")
			return
		}
		if !isParticipant {
			httpx.WriteError(w, http.StatusForbidden, "Not a participant")
			return
		}

		participants, err := h.conversationStore.GetParticipants(r.Context(), convID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to get participants")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{"participants": participants})
	})
}

// Presence handles fetching the presence status of friends for the authenticated user.
func (h *Handler) Presence() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			httpx.WriteError(w, http.StatusMethodNotAllowed, "Method not allowed")
			return
		}

		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
			return
		}

		friends, err := h.conversationStore.GetFriends(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to get friends")
			return
		}

		presenceInfo, err := h.presenceTracker.GetBulk(r.Context(), friends)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to get presence")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, presenceInfo)
	})
}

func extractConversationID(r *http.Request) (uuid.UUID, error) {
	idStr := r.URL.Query().Get("conversation_id")
	if idStr == "" {
		return uuid.Nil, fmt.Errorf("conversation_id is required")
	}
	return uuid.Parse(idStr)
}
