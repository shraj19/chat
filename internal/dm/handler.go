package dm

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	"chat-v2/internal/constants"
	"chat-v2/internal/domain"
	"chat-v2/internal/domain/ent"
	"chat-v2/internal/pkg/httpx"
	"chat-v2/internal/pkg/validator"
)

type Handler struct {
	repo    *Repository
	msgRepo domain.MessageRepository
	maxBody int64
}

func NewHandler(repo *Repository, msgRepo domain.MessageRepository) *Handler {
	return &Handler{
		repo:    repo,
		msgRepo: msgRepo,
		maxBody: constants.DefaultMaxRequestBody,
	}
}

// Create handles POST /api/dm/create
func (h *Handler) Create() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		var req CreateDMRequest
		if err := httpx.DecodeJSON(r, &req, h.maxBody); err != nil {
			switch {
			case errors.Is(err, httpx.ErrBodyTooLarge):
				httpx.WriteError(w, http.StatusRequestEntityTooLarge, "request body too large")
			default:
				httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
			}
			return
		}

		if err := validator.Validate(&req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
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

		httpx.WriteJSON(w, status, CreateDMResponse{
			DM:      toDirectConversationResponse(dm),
			Created: created,
		})
	}
}

// List handles GET /api/dm/list
func (h *Handler) List() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		dms, err := h.repo.ListByUserID(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to list direct conversations")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, ListDMResponse{
			DMs: toDirectConversationResponseList(dms),
		})
	}
}

// Messages handles GET /api/dm/{id}/messages
func (h *Handler) Messages() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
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

		pag, err := httpx.ParsePagination(r)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid pagination parameters")
			return
		}

		msgPage, err := h.msgRepo.FindByDMID(r.Context(), dmID, pag.Cursor, pag.Limit)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to fetch messages")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, msgPage)
	}
}