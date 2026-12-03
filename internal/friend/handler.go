package friend

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	"chat-v2/internal/constants"
	"chat-v2/internal/domain/ent"
	"chat-v2/internal/pkg/httpx"
	"chat-v2/internal/pkg/validator"
	"chat-v2/internal/storage/redis"
)

type Handler struct {
	repo    *Repository
	maxBody int64
}

func NewHandler(repo *Repository) *Handler {
	return &Handler{
		repo:    repo,
		maxBody: constants.DefaultMaxRequestBody,
	}
}

// PresenceTracker tracks user online/offline status.
type PresenceTracker interface {
	GetBulk(ctx context.Context, userIDs []uuid.UUID) (redis.PresenceInfo, error)
}

// Request handles POST /api/friend/request
func (h *Handler) Request() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		var body SendFriendRequestBody
		if err := httpx.DecodeJSON(r, &body, h.maxBody); err != nil {
			switch {
			case errors.Is(err, httpx.ErrBodyTooLarge):
				httpx.WriteError(w, http.StatusRequestEntityTooLarge, "request body too large")
			default:
				httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
			}
			return
		}

		if err := validator.Validate(&body); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}

		toUserID, err := uuid.Parse(body.ToUserID)
		if err != nil || toUserID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid to_user_id")
			return
		}

		req, err := h.repo.CreateRequest(r.Context(), userID, toUserID, body.Source)
		if err != nil {
			switch {
			case errors.Is(err, ErrSelfFriendRequest), errors.Is(err, ErrInvalidSource), errors.Is(err, ErrInvalidUserID):
				httpx.WriteError(w, http.StatusBadRequest, err.Error())
			case errors.Is(err, ErrAlreadyFriends):
				httpx.WriteError(w, http.StatusConflict, err.Error())
			case ent.IsConstraintError(err):
				httpx.WriteError(w, http.StatusNotFound, "target user not found")
			default:
				httpx.WriteError(w, http.StatusInternalServerError, "failed to create friend request")
			}
			return
		}

		httpx.WriteJSON(w, http.StatusCreated, CreateFriendRequestResponse{
			Request: toFriendRequestResponse(req),
		})
	}
}

// Accept handles POST /api/friend/{id}/accept
func (h *Handler) Accept() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		requestID, err := uuid.Parse(r.PathValue("id"))
		if err != nil || requestID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid request id")
			return
		}

		req, err := h.repo.AcceptRequest(r.Context(), requestID, userID)
		if err != nil {
			switch {
			case errors.Is(err, ErrInvalidRequestID):
				httpx.WriteError(w, http.StatusBadRequest, err.Error())
			case errors.Is(err, ErrUnauthorized):
				httpx.WriteError(w, http.StatusForbidden, err.Error())
			case errors.Is(err, ErrRequestNotPending):
				httpx.WriteError(w, http.StatusConflict, err.Error())
			case ent.IsNotFound(err):
				httpx.WriteError(w, http.StatusNotFound, "friend request not found")
			default:
				httpx.WriteError(w, http.StatusInternalServerError, "failed to accept friend request")
			}
			return
		}

		httpx.WriteJSON(w, http.StatusOK, CreateFriendRequestResponse{
			Request: toFriendRequestResponse(req),
		})
	}
}

// Reject handles POST /api/friend/{id}/reject
func (h *Handler) Reject() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		requestID, err := uuid.Parse(r.PathValue("id"))
		if err != nil || requestID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid request id")
			return
		}

		req, err := h.repo.RejectRequest(r.Context(), requestID, userID)
		if err != nil {
			switch {
			case errors.Is(err, ErrInvalidRequestID):
				httpx.WriteError(w, http.StatusBadRequest, err.Error())
			case errors.Is(err, ErrUnauthorized):
				httpx.WriteError(w, http.StatusForbidden, err.Error())
			case errors.Is(err, ErrRequestNotPending):
				httpx.WriteError(w, http.StatusConflict, err.Error())
			case ent.IsNotFound(err):
				httpx.WriteError(w, http.StatusNotFound, "friend request not found")
			default:
				httpx.WriteError(w, http.StatusInternalServerError, "failed to reject friend request")
			}
			return
		}

		httpx.WriteJSON(w, http.StatusOK, CreateFriendRequestResponse{
			Request: toFriendRequestResponse(req),
		})
	}
}

// Pending handles GET /api/friend/pending
func (h *Handler) Pending() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		requests, err := h.repo.ListPending(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to list pending friend requests")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, ListFriendRequestsResponse{
			Requests: toFriendRequestResponseList(requests),
		})
	}
}

// List handles GET /api/friend/list
func (h *Handler) List() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		friends, err := h.repo.ListFriends(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to list friends")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, ListFriendsResponse{
			Friends: toUserMinimalResponseList(friends),
		})
	}
}


// Presence handles GET /api/presence — returns online status of all user's friends
func (h *Handler) Presence(presenceTracker PresenceTracker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		// Get all accepted friends
		friends, err := h.repo.ListFriends(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to get friends list")
			return
		}

		// Extract friend IDs
		friendIDs := make([]uuid.UUID, len(friends))
		for i, f := range friends {
			friendIDs[i] = f.ID
		}

		// Get presence info
		presenceInfo, err := presenceTracker.GetBulk(r.Context(), friendIDs)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to get presence info")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, presenceInfo)
	}
}
