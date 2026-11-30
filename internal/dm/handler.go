package dm

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	"chat-v2/internal/domain"
	"chat-v2/internal/domain/ent"
	"chat-v2/internal/message"
	"chat-v2/internal/pkg/httpx"
)

type Handler struct {
	repo    *Repository
	msgRepo *message.MongoRepository
}

func NewHandler(repo *Repository, msgRepo *message.MongoRepository) *Handler {
	return &Handler{
		repo:    repo,
		msgRepo: msgRepo,
	}
}

type createDMRequest struct {
	TargetUserID string `json:"target_user_id"`
}

// Create handles POST /api/dm/create
func (h *Handler) Create() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		var req createDMRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		targetID, err := uuid.Parse(req.TargetUserID)
		if err != nil || targetID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid target_user_id")
			return
		}

		dm, created, err := h.repo.GetOrCreateDM(r.Context(), userID, targetID)
		if err != nil {
			if errors.Is(err, ErrInvalidParticipants) {
				httpx.WriteError(w, http.StatusBadRequest, err.Error())
				return
			}
			httpx.WriteError(w, http.StatusInternalServerError, "failed to create direct conversation")
			return
		}

		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}

		httpx.WriteJSON(w, status, map[string]any{
			"dm":      dm,
			"created": created,
		})
	}
}

// List handles GET /api/dm/list
func (h *Handler) List() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		dms, err := h.repo.ListByUserID(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to list direct conversations")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"dms": dms,
		})
	}
}

// Messages handles GET /api/dm/{id}/messages
func (h *Handler) Messages() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		dmID, err := uuid.Parse(r.PathValue("id"))
		if err != nil || dmID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid dm id")
			return
		}

		isMember, err := h.repo.IsParticipant(r.Context(), dmID, userID)
		if err != nil {
			if ent.IsNotFound(err) {
				httpx.WriteError(w, http.StatusNotFound, "direct conversation not found")
				return
			}
			httpx.WriteError(w, http.StatusInternalServerError, "failed to verify membership")
			return
		}
		if !isMember {
			httpx.WriteError(w, http.StatusForbidden, "not a participant in this conversation")
			return
		}

		limit := 50
		if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
			if parsed, err := strconv.Atoi(rawLimit); err == nil && parsed > 0 && parsed <= 100 {
				limit = parsed
			}
		}

		var cursor *domain.MessageCursor
		if rawCursor := r.URL.Query().Get("cursor"); rawCursor != "" {
			var err error
			cursor, err = domain.DecodeMessageCursor(rawCursor)
			if err != nil {
				httpx.WriteError(w, http.StatusBadRequest, "invalid cursor")
				return
			}
		}

		msgPage, err := h.msgRepo.FindByDMID(r.Context(), dmID, cursor, limit)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to fetch messages")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, msgPage)
	}
}