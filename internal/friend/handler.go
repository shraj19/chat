package friend

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	"chat-v2/internal/domain/ent"
	"chat-v2/internal/pkg/httpx"
)

type Handler struct {
	repo *Repository
}

func NewHandler(repo *Repository) *Handler {
	return &Handler{
		repo: repo,
	}
}

type sendFriendRequestBody struct {
	ToUserID string `json:"to_user_id"`
	Source   string `json:"source"` // optional: "direct", "random", "interest", "group"
}

// Request handles POST /api/friend/request
func (h *Handler) Request() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		var body sendFriendRequestBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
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

		httpx.WriteJSON(w, http.StatusCreated, map[string]any{
			"request": req,
		})
	}
}

// Accept handles POST /api/friend/{id}/accept
func (h *Handler) Accept() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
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

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"request": req,
		})
	}
}

// Reject handles POST /api/friend/{id}/reject
func (h *Handler) Reject() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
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

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"request": req,
		})
	}
}

// Pending handles GET /api/friend/pending
func (h *Handler) Pending() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		requests, err := h.repo.ListPending(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to list pending friend requests")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"requests": requests,
		})
	}
}

// List handles GET /api/friend/list
func (h *Handler) List() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok || userID == uuid.Nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		friends, err := h.repo.ListFriends(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to list friends")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"friends": friends,
		})
	}
}
