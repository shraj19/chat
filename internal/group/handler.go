package group

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	entgroup "chat-v2/internal/domain/ent/group"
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

type createGroupRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"` // "public" or "private"
}

// Create handles POST /api/group/create
func (h *Handler) Create() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		var req createGroupRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		if req.Name == "" {
			httpx.WriteError(w, http.StatusBadRequest, "name is required")
			return
		}

		groupType := groupTypeFromString(req.Type)

		grp, created, err := h.repo.GetOrCreateGroup(r.Context(), req.Name, req.Description, userID, groupType)
		if err != nil {
			if errors.Is(err, ErrInvalidGroupName) || errors.Is(err, ErrInvalidOwnerID) {
				httpx.WriteError(w, http.StatusBadRequest, err.Error())
				return
			}
			httpx.WriteError(w, http.StatusInternalServerError, "failed to create group")
			return
		}

		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}

		httpx.WriteJSON(w, status, map[string]any{
			"group":   grp,
			"created": created,
		})
	}
}

// List handles GET /api/group/list
func (h *Handler) List() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		groups, err := h.repo.ListByUserID(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to list groups")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"groups": groups,
		})
	}
}

// Public handles GET /api/group/public
func (h *Handler) Public() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		groups, err := h.repo.ListPublicGroups(r.Context())
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to list public groups")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"groups": groups,
		})
	}
}

func groupTypeFromString(s string) entgroup.Type {
	switch s {
	case "public":
		return entgroup.TypePublic
	default:
		return entgroup.TypePrivate
	}
}
