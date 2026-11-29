package group

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	"chat-v2/internal/domain/ent"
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

// GetMessages handles GET /api/group/{id}/messages
func (h *Handler) GetMessages() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		groupIDStr := r.URL.Query().Get("group_id")
		groupID, err := uuid.Parse(groupIDStr)
		if err != nil || groupID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid group_id")
			return
		}

		isMember, err := h.repo.IsMember(r.Context(), groupID, userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to check membership")
			return
		}
		if !isMember {
			httpx.WriteError(w, http.StatusForbidden, "not a member of the group")
			return
		}

		messages, err := h.msgRepo.FindByGroupID(r.Context(), groupID, nil, 50)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to fetch messages")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"messages": messages,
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

// Join handles POST /api/group/{id}/join — creates a pending join request
func (h *Handler) Join() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		groupID, err := uuid.Parse(r.PathValue("id"))
		if err != nil || groupID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid group id")
			return
		}

		req, err := h.repo.RequestJoin(r.Context(), groupID, userID)
		if err != nil {
			switch {
			case errors.Is(err, ErrAlreadyMember):
				httpx.WriteError(w, http.StatusConflict, err.Error())
			case ent.IsNotFound(err), ent.IsConstraintError(err):
				httpx.WriteError(w, http.StatusNotFound, "group not found")
			default:
				httpx.WriteError(w, http.StatusInternalServerError, "failed to submit join request")
			}
			return
		}

		httpx.WriteJSON(w, http.StatusAccepted, map[string]any{
			"request": req,
		})
	}
}

// PendingRequests handles GET /api/group/{id}/requests — lists pending join requests (admin only)
func (h *Handler) PendingRequests() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		groupID, err := uuid.Parse(r.PathValue("id"))
		if err != nil || groupID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid group id")
			return
		}

		requests, err := h.repo.ListPendingJoinRequests(r.Context(), groupID, userID)
		if err != nil {
			if errors.Is(err, ErrNotGroupAdmin) {
				httpx.WriteError(w, http.StatusForbidden, err.Error())
				return
			}
			httpx.WriteError(w, http.StatusInternalServerError, "failed to fetch join requests")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"requests": requests,
		})
	}
}

// ApproveRequest handles POST /api/group/{id}/requests/{requestId}/approve — admin approves a member
func (h *Handler) ApproveRequest() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		groupID, err := uuid.Parse(r.PathValue("id"))
		if err != nil || groupID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid group id")
			return
		}

		requestID, err := uuid.Parse(r.PathValue("requestId"))
		if err != nil || requestID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid request id")
			return
		}

		member, err := h.repo.ApproveJoinRequest(r.Context(), groupID, requestID, userID)
		if err != nil {
			switch {
			case errors.Is(err, ErrNotGroupAdmin):
				httpx.WriteError(w, http.StatusForbidden, err.Error())
			case errors.Is(err, ErrJoinRequestNotPending):
				httpx.WriteError(w, http.StatusConflict, err.Error())
			case ent.IsNotFound(err):
				httpx.WriteError(w, http.StatusNotFound, "join request not found")
			default:
				httpx.WriteError(w, http.StatusInternalServerError, "failed to approve join request")
			}
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"member": member,
		})
	}
}

// RejectRequest handles POST /api/group/{id}/requests/{requestId}/reject — admin rejects a join request
func (h *Handler) RejectRequest() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		groupID, err := uuid.Parse(r.PathValue("id"))
		if err != nil || groupID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid group id")
			return
		}

		requestID, err := uuid.Parse(r.PathValue("requestId"))
		if err != nil || requestID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid request id")
			return
		}

		req, err := h.repo.RejectJoinRequest(r.Context(), groupID, requestID, userID)
		if err != nil {
			switch {
			case errors.Is(err, ErrNotGroupAdmin):
				httpx.WriteError(w, http.StatusForbidden, err.Error())
			case errors.Is(err, ErrJoinRequestNotPending):
				httpx.WriteError(w, http.StatusConflict, err.Error())
			case ent.IsNotFound(err):
				httpx.WriteError(w, http.StatusNotFound, "join request not found")
			default:
				httpx.WriteError(w, http.StatusInternalServerError, "failed to reject join request")
			}
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"request": req,
		})
	}
}
