package group

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	"chat-v2/internal/domain"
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

		groupID, err := uuid.Parse(r.PathValue("id"))
		if err != nil || groupID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid group id")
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

		msgPage, err := h.msgRepo.FindByGroupID(r.Context(), groupID, cursor, limit)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to fetch messages")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, msgPage)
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

// Join handles POST /api/group/{id}/join.
// Public groups add the user directly as a member (200 OK).
// Private groups create a pending join request (202 Accepted).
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

		grp, err := h.repo.GetByID(r.Context(), groupID)
		if err != nil {
			switch {
			case errors.Is(err, ErrInvalidGroupID):
				httpx.WriteError(w, http.StatusBadRequest, err.Error())
			case ent.IsNotFound(err):
				httpx.WriteError(w, http.StatusNotFound, "group not found")
			default:
				httpx.WriteError(w, http.StatusInternalServerError, "failed to fetch group")
			}
			return
		}

		if grp.Type == entgroup.TypePublic {
			member, err := h.repo.AddMember(r.Context(), groupID, userID, "member")
			if err != nil {
				switch {
				case errors.Is(err, ErrAlreadyMember):
					httpx.WriteError(w, http.StatusConflict, err.Error())
				default:
					httpx.WriteError(w, http.StatusInternalServerError, "failed to join group")
				}
				return
			}

			httpx.WriteJSON(w, http.StatusOK, map[string]any{
				"member": member,
			})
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
