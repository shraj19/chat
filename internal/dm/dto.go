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
	ID            uuid.UUID `json:"id"`
	Participant1  uuid.UUID `json:"participant1"`
	Participant2  uuid.UUID `json:"participant2"`
	LastMessageAt time.Time `json:"last_message_at,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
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
		Participant1:  dc.User1ID,
		Participant2:  dc.User2ID,
		LastMessageAt: *dc.LastMessageAt,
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
