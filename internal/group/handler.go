package group

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	"chat-v2/internal/constants"
	"chat-v2/internal/domain"
	"chat-v2/internal/domain/ent"
	entgroup "chat-v2/internal/domain/ent/group"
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

// Create handles POST /api/group/create
func (h *Handler) Create() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		var req CreateGroupRequest
		if err := httpx.DecodeJSON(r, &req, h.maxBody); err != nil {
			switch {
			case errors.Is(err, httpx.ErrBodyTooLarge):
				httpx.WriteError(w, http.StatusRequestEntityTooLarge, "request body too large")
			default:
				httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
			}
			return
		}

		if strings.TrimSpace(req.Name) == "" {
			httpx.WriteError(w, http.StatusBadRequest, "name is required")
			return
		}

		if err := validator.Validate(&req); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}

		groupType, err := groupTypeFromString(req.Type)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}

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

		httpx.WriteJSON(w, status, CreateGroupResponse{
			Group:   toGroupResponse(grp),
			Created: created,
		})
	}
}

// List handles GET /api/group/list
func (h *Handler) List() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		groups, err := h.repo.ListByUserID(r.Context(), userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to list groups")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, ListGroupResponse{
			Groups: toGroupResponseList(groups),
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

		httpx.WriteJSON(w, http.StatusOK, ListGroupResponse{
			Groups: toGroupResponseList(groups),
		})
	}
}

// GetMessages handles GET /api/group/{id}/messages
func (h *Handler) GetMessages() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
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

		pag, err := httpx.ParsePagination(r)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid pagination parameters")
			return
		}

		msgPage, err := h.msgRepo.FindByGroupID(r.Context(), groupID, pag.Cursor, pag.Limit)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to fetch messages")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, msgPage)
	}
}

func groupTypeFromString(s string) (entgroup.Type, error) {
	switch s {
	case "public":
		return entgroup.TypePublic, nil
	case "private", "":
		return entgroup.TypePrivate, nil
	default:
		return "", fmt.Errorf("invalid group type: %s", s)
	}
}

// Join handles POST /api/group/{id}/join.
// Public groups add the user directly as a member (200 OK).
// Private groups create a pending join request (202 Accepted).
func (h *Handler) Join() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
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

			memberResp := toGroupMemberResponse(member)
			httpx.WriteJSON(w, http.StatusOK, JoinResponse{
				Member: &memberResp,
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

		reqResp := toJoinRequestResponse(req)
		httpx.WriteJSON(w, http.StatusAccepted, JoinResponse{
			Request: &reqResp,
		})
	}
}

// PendingRequests handles GET /api/group/{id}/requests — lists pending join requests (admin only)
func (h *Handler) PendingRequests() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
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

		httpx.WriteJSON(w, http.StatusOK, ListPendingRequestsResponse{
			Requests: toJoinRequestResponseList(requests),
		})
	}
}

// ApproveRequest handles POST /api/group/{id}/requests/{requestId}/approve — admin approves a member
func (h *Handler) ApproveRequest() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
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

		memberResp := toGroupMemberResponse(member)
		httpx.WriteJSON(w, http.StatusOK, JoinResponse{
			Member: &memberResp,
		})
	}
}

// RejectRequest handles POST /api/group/{id}/requests/{requestId}/reject — admin rejects a join request
func (h *Handler) RejectRequest() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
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

		reqResp := toJoinRequestResponse(req)
		httpx.WriteJSON(w, http.StatusOK, JoinResponse{
			Request: &reqResp,
		})
	}
}

// Leave handles POST /api/group/{id}/leave.
// Returns 403 Forbidden if the group owner attempts to leave without transferring ownership.
func (h *Handler) Leave() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		groupID, ok := parsePathUUID(w, r, "id", "invalid group id")
		if !ok {
			return
		}

		if err := h.repo.LeaveGroup(r.Context(), groupID, userID); err != nil {
			writeGroupActionError(w, err, "failed to leave group")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"success": true,
		})
	}
}

// TransferOwnership handles POST /api/group/{id}/transfer (owner only).
func (h *Handler) TransferOwnership() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		groupID, ok := parsePathUUID(w, r, "id", "invalid group id")
		if !ok {
			return
		}

		var req TransferOwnershipRequest
		if err := httpx.DecodeJSON(r, &req, h.maxBody); err != nil {
			switch {
			case errors.Is(err, httpx.ErrBodyTooLarge):
				httpx.WriteError(w, http.StatusRequestEntityTooLarge, "request body too large")
			default:
				httpx.WriteError(w, http.StatusBadRequest, "invalid new_owner_id")
			}
			return
		}
		if req.NewOwnerID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid new_owner_id")
			return
		}

		if err := h.repo.TransferOwnership(r.Context(), groupID, userID, req.NewOwnerID); err != nil {
			writeGroupActionError(w, err, "failed to transfer ownership")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"success": true,
		})
	}
}

// PromoteToAdmin handles POST /api/group/{id}/members/{userId}/promote (owner only).
func (h *Handler) PromoteToAdmin() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		groupID, ok := parsePathUUID(w, r, "id", "invalid group id")
		if !ok {
			return
		}

		targetID, ok := parsePathUUID(w, r, "userId", "invalid user id")
		if !ok {
			return
		}

		member, err := h.repo.PromoteToAdmin(r.Context(), groupID, userID, targetID)
		if err != nil {
			writeGroupActionError(w, err, "failed to promote member")
			return
		}

		memberResp := toGroupMemberResponse(member)
		httpx.WriteJSON(w, http.StatusOK, JoinResponse{
			Member: &memberResp,
		})
	}
}

// DemoteToMember handles POST /api/group/{id}/members/{userId}/demote (owner only).
func (h *Handler) DemoteToMember() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		groupID, ok := parsePathUUID(w, r, "id", "invalid group id")
		if !ok {
			return
		}

		targetID, ok := parsePathUUID(w, r, "userId", "invalid user id")
		if !ok {
			return
		}

		member, err := h.repo.DemoteToMember(r.Context(), groupID, userID, targetID)
		if err != nil {
			writeGroupActionError(w, err, "failed to demote member")
			return
		}

		memberResp := toGroupMemberResponse(member)
		httpx.WriteJSON(w, http.StatusOK, JoinResponse{
			Member: &memberResp,
		})
	}
}

// KickMember handles POST /api/group/{id}/members/{userId}/kick (owner or admin).
func (h *Handler) KickMember() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		groupID, ok := parsePathUUID(w, r, "id", "invalid group id")
		if !ok {
			return
		}

		targetID, ok := parsePathUUID(w, r, "userId", "invalid user id")
		if !ok {
			return
		}

		if err := h.repo.KickMember(r.Context(), groupID, userID, targetID); err != nil {
			writeGroupActionError(w, err, "failed to kick member")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"success": true,
		})
	}
}

// DeleteGroup handles DELETE /api/group/{id} (owner only).
func (h *Handler) DeleteGroup() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		groupID, ok := parsePathUUID(w, r, "id", "invalid group id")
		if !ok {
			return
		}

		if err := h.repo.DeleteGroup(r.Context(), groupID, userID); err != nil {
			writeGroupActionError(w, err, "failed to delete group")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, DeleteGroupResponse{
			Success: true,
		})
	}
}

func parsePathUUID(w http.ResponseWriter, r *http.Request, param, errMsg string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(param))
	if err != nil || id == uuid.Nil {
		httpx.WriteError(w, http.StatusBadRequest, errMsg)
		return uuid.Nil, false
	}
	return id, true
}

func writeGroupActionError(w http.ResponseWriter, err error, fallbackMsg string) {
	switch {
	case errors.Is(err, ErrInvalidGroupID), errors.Is(err, ErrInvalidUserID),
		errors.Is(err, ErrInvalidOwnerID), errors.Is(err, ErrInvalidRole):
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrOwnerCannotLeave), errors.Is(err, ErrNotGroupOwner),
		errors.Is(err, ErrNotGroupAdmin), errors.Is(err, ErrCannotKickOwner),
		errors.Is(err, ErrCannotKickAdmin), errors.Is(err, ErrCannotPromoteAdmin),
		errors.Is(err, ErrCannotDemoteOwner):
		httpx.WriteError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrNotGroupMember), ent.IsNotFound(err):
		httpx.WriteError(w, http.StatusNotFound, err.Error())
	default:
		httpx.WriteError(w, http.StatusInternalServerError, fallbackMsg)
	}
}

// Members handles GET /api/group/{id}/members
func (h *Handler) Members() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		groupID, err := uuid.Parse(r.PathValue("id"))
		if err != nil || groupID == uuid.Nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid group id")
			return
		}

		// Verify user is a member
		isMember, err := h.repo.IsMember(r.Context(), groupID, userID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to verify membership")
			return
		}
		if !isMember {
			httpx.WriteError(w, http.StatusForbidden, "user is not a member of this group")
			return
		}

		members, err := h.repo.GetMembers(r.Context(), groupID)
		if err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "failed to fetch members")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]any{
			"members": toGroupMemberResponseList(members),
		})
	}
}
