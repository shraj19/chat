package friend

import (
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
)

// Request DTOs

type SendFriendRequestBody struct {
	ToUserID string `json:"to_user_id" validate:"required"`
	Source   string `json:"source"` // optional: "direct", "random", "interest", "group"
}

// Response DTOs

type FriendRequestResponse struct {
	ID        uuid.UUID `json:"id"`
	FromUserID uuid.UUID `json:"from_user_id"`
	ToUserID   uuid.UUID `json:"to_user_id"`
	Status    string    `json:"status"`
	Source    string    `json:"source"`
	CreatedAt time.Time `json:"created_at"`
	// Note: SourceConversationID, RespondedAt are optional fields (for context tracking)
	// and not currently used in MVP. Add when implementing advanced matching.
}

type CreateFriendRequestResponse struct {
	Request FriendRequestResponse `json:"request"`
}

type ListFriendRequestsResponse struct {
	Requests []FriendRequestResponse `json:"requests"`
}

type UserMinimalResponse struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
}

type ListFriendsResponse struct {
	Friends []UserMinimalResponse `json:"friends"`
}

// Mapping functions

func toFriendRequestResponse(fr *ent.FriendRequest) FriendRequestResponse {
	return FriendRequestResponse{
		ID:         fr.ID,
		FromUserID: fr.FromUserID,
		ToUserID:   fr.ToUserID,
		Status:     string(fr.Status),
		Source:     string(fr.Source),
		CreatedAt:  fr.CreatedAt,
	}
}

func toFriendRequestResponseList(requests []*ent.FriendRequest) []FriendRequestResponse {
	if requests == nil {
		return []FriendRequestResponse{}
	}
	result := make([]FriendRequestResponse, len(requests))
	for i, r := range requests {
		result[i] = toFriendRequestResponse(r)
	}
	return result
}

func toUserMinimalResponse(u *ent.User) UserMinimalResponse {
	return UserMinimalResponse{
		ID:       u.ID,
		Username: u.Username,
	}
}

func toUserMinimalResponseList(users []*ent.User) []UserMinimalResponse {
	if users == nil {
		return []UserMinimalResponse{}
	}
	result := make([]UserMinimalResponse, len(users))
	for i, u := range users {
		result[i] = toUserMinimalResponse(u)
	}
	return result
}
