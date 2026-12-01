package dm

import (
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
)

// Request DTOs

type CreateDMRequest struct {
	TargetUserID string `json:"target_user_id" validate:"required"`
}

// Response DTOs

type DirectConversationResponse struct {
	ID            uuid.UUID  `json:"id"`
	User1ID       uuid.UUID  `json:"user1_id"`
	User2ID       uuid.UUID  `json:"user2_id"`
	LastMessageAt *time.Time `json:"last_message_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

type CreateDMResponse struct {
	DM      DirectConversationResponse `json:"dm"`
	Created bool                       `json:"created"`
}

type ListDMResponse struct {
	DMs []DirectConversationResponse `json:"dms"`
}

// Mapping functions

func toDirectConversationResponse(dc *ent.DirectConversation) DirectConversationResponse {
	return DirectConversationResponse{
		ID:            dc.ID,
		User1ID:       dc.User1ID,
		User2ID:       dc.User2ID,
		LastMessageAt: dc.LastMessageAt,
		CreatedAt:     dc.CreatedAt,
	}
}

func toDirectConversationResponseList(dcs []*ent.DirectConversation) []DirectConversationResponse {
	if dcs == nil {
		return []DirectConversationResponse{}
	}
	result := make([]DirectConversationResponse, len(dcs))
	for i, dc := range dcs {
		result[i] = toDirectConversationResponse(dc)
	}
	return result
}
