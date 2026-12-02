package group

import (
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	entgroup "chat-v2/internal/domain/ent/group"
)

// Request DTOs

type CreateGroupRequest struct {
	Name        string `json:"name" validate:"required"`
	Description string `json:"description"`
	Type        string `json:"type"` // "public" or "private"
}

type TransferOwnershipRequest struct {
	NewOwnerID uuid.UUID `json:"new_owner_id" validate:"required"`
}

type KickMemberRequest struct {
	// empty body, userId in path
}

// Response DTOs

type DeleteGroupResponse struct {
	Success bool `json:"success"`
}

type GroupResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Type        string    `json:"type"` // "public" or "private"
	OwnerID     uuid.UUID `json:"owner_id"`
	MemberCount int       `json:"member_count"`
	CreatedAt   time.Time `json:"created_at"`
	// Note: Description, AvatarURL, LastMessage* fields are optional and
	// not currently used in MVP. Add when needed for specific features.
}

type CreateGroupResponse struct {
	Group   GroupResponse `json:"group"`
	Created bool          `json:"created"`
}

type ListGroupResponse struct {
	Groups []GroupResponse `json:"groups"`
}

type GroupMemberResponse struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	GroupID   uuid.UUID `json:"group_id"`
	Role      string    `json:"role"`
	JoinedAt  time.Time `json:"joined_at"`
}

type JoinRequestResponse struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"user_id"`
	GroupID   uuid.UUID  `json:"group_id"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	HandledBy *uuid.UUID `json:"handled_by,omitempty"`
	HandledAt *time.Time `json:"handled_at,omitempty"`
	// Note: Message is an optional field (for future approval workflow)
	// and not currently used in MVP. Add when implementing approval actions.
}

type JoinResponse struct {
	Member  *GroupMemberResponse  `json:"member,omitempty"`
	Request *JoinRequestResponse `json:"request,omitempty"`
}

type ListPendingRequestsResponse struct {
	Requests []JoinRequestResponse `json:"requests"`
}

// Mapping functions

func toGroupResponse(g *ent.Group) GroupResponse {
	typeStr := "private"
	if g.Type == entgroup.TypePublic {
		typeStr = "public"
	}
	return GroupResponse{
		ID:          g.ID,
		Name:        g.Name,
		Type:        typeStr,
		OwnerID:     g.OwnerID,
		MemberCount: g.MemberCount,
		CreatedAt:   g.CreatedAt,
	}
}

func toGroupResponseList(groups []*ent.Group) []GroupResponse {
	if groups == nil {
		return []GroupResponse{}
	}
	result := make([]GroupResponse, len(groups))
	for i, g := range groups {
		result[i] = toGroupResponse(g)
	}
	return result
}

func toGroupMemberResponse(m *ent.GroupMember) GroupMemberResponse {
	return GroupMemberResponse{
		ID:       m.ID,
		UserID:   m.UserID,
		GroupID:  m.GroupID,
		Role:     string(m.Role),
		JoinedAt: m.JoinedAt,
	}
}

func toGroupMemberResponseList(members []*ent.GroupMember) []GroupMemberResponse {
	if members == nil {
		return []GroupMemberResponse{}
	}
	result := make([]GroupMemberResponse, len(members))
	for i, m := range members {
		result[i] = toGroupMemberResponse(m)
	}
	return result
}

func toJoinRequestResponse(r *ent.GroupJoinRequest) JoinRequestResponse {
	return JoinRequestResponse{
		ID:        r.ID,
		UserID:    r.UserID,
		GroupID:   r.GroupID,
		Status:    string(r.Status),
		CreatedAt: r.CreatedAt,
		HandledBy: r.HandledBy,
		HandledAt: r.HandledAt,
	}
}

func toJoinRequestResponseList(requests []*ent.GroupJoinRequest) []JoinRequestResponse {
	if requests == nil {
		return []JoinRequestResponse{}
	}
	result := make([]JoinRequestResponse, len(requests))
	for i, r := range requests {
		result[i] = toJoinRequestResponse(r)
	}
	return result
}
