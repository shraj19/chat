package group

import (
	"context"
	"errors"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/domain/ent/group"
	"chat-v2/internal/domain/ent/groupmember"
	"chat-v2/internal/domain/ent/groupjoinrequest"
)

var (
	ErrInvalidGroupName      = errors.New("invalid group name")
	ErrInvalidOwnerID        = errors.New("invalid owner ID")
	ErrInvalidGroupID        = errors.New("invalid group ID")
	ErrInvalidUserID         = errors.New("invalid user ID")
	ErrInvalidRole           = errors.New("invalid member role")
	ErrAlreadyMember         = errors.New("user is already a group member")
	ErrJoinRequestExists     = errors.New("join request already pending")
	ErrInvalidJoinRequestID  = errors.New("invalid join request ID")
	ErrJoinRequestNotPending = errors.New("join request is not pending")
	ErrNotGroupAdmin         = errors.New("user is not an admin of this group")
)

type Repository struct {
	client *ent.Client
}

func NewRepository(client *ent.Client) *Repository {
	return &Repository{
		client: client,
	}
}

// GetByID fetches a single group by its ID.
// Returns ent.IsNotFound error if the group does not exist.
func (r *Repository) GetByID(ctx context.Context, groupID uuid.UUID) (*ent.Group, error) {
	if groupID == uuid.Nil {
		return nil, ErrInvalidGroupID
	}
	return r.client.Group.Get(ctx, groupID)
}

// GetOrCreateGroup retrieves an existing group owned by ownerID with the given name,
// or creates a new group and adds ownerID as an "owner" member inside a transaction.
func (r *Repository) GetOrCreateGroup(
	ctx context.Context,
	name, description string,
	ownerID uuid.UUID,
	groupType group.Type,
) (*ent.Group, bool, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return nil, false, ErrInvalidGroupName
	}
	if ownerID == uuid.Nil {
		return nil, false, ErrInvalidOwnerID
	}
	if groupType == "" {
		groupType = group.TypePrivate
	}

	// Check if this owner already has a group with the same name
	existing, err := r.client.Group.
		Query().
		Where(
			group.OwnerIDEQ(ownerID),
			group.NameEQ(trimmedName),
		).
		Only(ctx)
	if err == nil {
		return existing, false, nil
	}
	if !ent.IsNotFound(err) {
		return nil, false, err
	}

	// Create group + owner membership atomically
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, false, err
	}

	createBuilder := tx.Group.
		Create().
		SetName(trimmedName).
		SetOwnerID(ownerID).
		SetType(groupType)

	if desc := strings.TrimSpace(description); desc != "" {
		createBuilder.SetDescription(desc)
	}

	grp, err := createBuilder.Save(ctx)
	if err != nil {
		_ = tx.Rollback()
		return nil, false, err
	}

	_, err = tx.GroupMember.
		Create().
		SetGroupID(grp.ID).
		SetUserID(ownerID).
		SetRole(groupmember.RoleAdmin).
		Save(ctx)
	if err != nil {
		_ = tx.Rollback()
		return nil, false, err
	}

	if err := tx.Commit(); err != nil {
		return nil, false, err
	}

	return grp, true, nil
}

// AddMember adds a user to a group with the specified role (defaults to "member").
// If the user is already a member, it returns the existing membership record.
func (r *Repository) AddMember(
	ctx context.Context,
	groupID, userID uuid.UUID,
	role string,
) (*ent.GroupMember, error) {
	if groupID == uuid.Nil {
		return nil, ErrInvalidGroupID
	}
	if userID == uuid.Nil {
		return nil, ErrInvalidUserID
	}

	memberRole := groupmember.RoleMember
	if strings.TrimSpace(role) != "" {
		memberRole = groupmember.Role(strings.ToLower(strings.TrimSpace(role)))
		if err := groupmember.RoleValidator(memberRole); err != nil {
			return nil, ErrInvalidRole
		}
	}

	member, err := r.client.GroupMember.
		Create().
		SetGroupID(groupID).
		SetUserID(userID).
		SetRole(memberRole).
		Save(ctx)
	if err == nil {
		return member, nil
	}

	// Handle duplicate membership gracefully
	if ent.IsConstraintError(err) {
		existing, queryErr := r.client.GroupMember.
			Query().
			Where(
				groupmember.GroupIDEQ(groupID),
				groupmember.UserIDEQ(userID),
			).
			Only(ctx)
		if queryErr != nil {
			return nil, queryErr
		}
		return existing, nil
	}

	return nil, err
}

// ListByUserID returns all groups where userID is a member, ordered by recent activity.
func (r *Repository) ListByUserID(
	ctx context.Context,
	userID uuid.UUID,
) ([]*ent.Group, error) {
	if userID == uuid.Nil {
		return nil, ErrInvalidUserID
	}

	return r.client.Group.
		Query().
		Where(
			group.HasMembersWith(
				groupmember.UserIDEQ(userID),
			),
		).
		Order(
			group.ByLastMessageAt(sql.OrderDesc(), sql.OrderNullsLast()),
			group.ByCreatedAt(sql.OrderDesc()),
		).
		All(ctx)
}

// ListPublicGroups returns all browseable public groups, newest first.
func (r *Repository) ListPublicGroups(ctx context.Context) ([]*ent.Group, error) {
	return r.client.Group.
		Query().
		Where(
			group.TypeEQ(group.TypePublic),
		).
		Order(
			group.ByCreatedAt(sql.OrderDesc()),
		).
		All(ctx)
}

// IsMember checks whether userID belongs to groupID.
func (r *Repository) IsMember(ctx context.Context, groupID, userID uuid.UUID) (bool, error) {
	if groupID == uuid.Nil {
		return false, ErrInvalidGroupID
	}
	if userID == uuid.Nil {
		return false, ErrInvalidUserID
	}

	return r.client.GroupMember.
		Query().
		Where(
			groupmember.GroupIDEQ(groupID),
			groupmember.UserIDEQ(userID),
		).
		Exist(ctx)
}

// IsAdmin checks whether userID is an admin of groupID.
func (r *Repository) IsAdmin(ctx context.Context, groupID, userID uuid.UUID) (bool, error) {
	if groupID == uuid.Nil {
		return false, ErrInvalidGroupID
	}
	if userID == uuid.Nil {
		return false, ErrInvalidUserID
	}

	return r.client.GroupMember.
		Query().
		Where(
			groupmember.GroupIDEQ(groupID),
			groupmember.UserIDEQ(userID),
			groupmember.RoleEQ(groupmember.RoleAdmin),
		).
		Exist(ctx)
}

// RequestJoin creates a pending GroupJoinRequest for userID to join groupID.
func (r *Repository) RequestJoin(
	ctx context.Context,
	groupID, userID uuid.UUID,
) (*ent.GroupJoinRequest, error) {
	if groupID == uuid.Nil {
		return nil, ErrInvalidGroupID
	}
	if userID == uuid.Nil {
		return nil, ErrInvalidUserID
	}

	// 1. Reject if already a member
	isMember, err := r.IsMember(ctx, groupID, userID)
	if err != nil {
		return nil, err
	}
	if isMember {
		return nil, ErrAlreadyMember
	}

	// 2. Return existing pending request if one already exists
	existing, err := r.client.GroupJoinRequest.
		Query().
		Where(
			groupjoinrequest.GroupIDEQ(groupID),
			groupjoinrequest.UserIDEQ(userID),
			groupjoinrequest.StatusEQ(groupjoinrequest.StatusPending),
		).
		First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return nil, err
	}
	if err == nil && existing != nil {
		return existing, nil
	}

	// 3. Create new pending join request
	return r.client.GroupJoinRequest.
		Create().
		SetGroupID(groupID).
		SetUserID(userID).
		SetStatus(groupjoinrequest.StatusPending).
		Save(ctx)
}

// ListPendingJoinRequests returns all pending join requests for a group (admin only).
func (r *Repository) ListPendingJoinRequests(
	ctx context.Context,
	groupID, adminID uuid.UUID,
) ([]*ent.GroupJoinRequest, error) {
	isAdmin, err := r.IsAdmin(ctx, groupID, adminID)
	if err != nil {
		return nil, err
	}
	if !isAdmin {
		return nil, ErrNotGroupAdmin
	}

	return r.client.GroupJoinRequest.
		Query().
		Where(
			groupjoinrequest.GroupIDEQ(groupID),
			groupjoinrequest.StatusEQ(groupjoinrequest.StatusPending),
		).
		WithUser().
		Order(
			groupjoinrequest.ByCreatedAt(sql.OrderDesc()),
		).
		All(ctx)
}

// ApproveJoinRequest verifies adminID is an admin, marks the request approved,
// and creates the GroupMember row atomically inside a transaction.
func (r *Repository) ApproveJoinRequest(
	ctx context.Context,
	groupID, requestID, adminID uuid.UUID,
) (*ent.GroupMember, error) {
	if requestID == uuid.Nil {
		return nil, ErrInvalidJoinRequestID
	}

	isAdmin, err := r.IsAdmin(ctx, groupID, adminID)
	if err != nil {
		return nil, err
	}
	if !isAdmin {
		return nil, ErrNotGroupAdmin
	}

	req, err := r.client.GroupJoinRequest.
		Query().
		Where(
			groupjoinrequest.IDEQ(requestID),
			groupjoinrequest.GroupIDEQ(groupID),
		).
		Only(ctx)
	if err != nil {
		return nil, err
	}
	if req.Status != groupjoinrequest.StatusPending {
		return nil, ErrJoinRequestNotPending
	}

	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, err
	}

	// Update request status
	_, err = tx.GroupJoinRequest.
		UpdateOneID(req.ID).
		SetStatus(groupjoinrequest.StatusAccepted).
		Save(ctx)
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}

	member, err := tx.GroupMember.
		Create().
		SetGroupID(groupID).
		SetUserID(req.UserID).
		SetRole(groupmember.RoleMember).
		Save(ctx)
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return member, nil
}

// RejectJoinRequest verifies adminID is an admin of groupID and marks a pending join request as rejected.
func (r *Repository) RejectJoinRequest(
	ctx context.Context,
	groupID, requestID, adminID uuid.UUID,
) (*ent.GroupJoinRequest, error) {
	if requestID == uuid.Nil {
		return nil, ErrInvalidJoinRequestID
	}

	isAdmin, err := r.IsAdmin(ctx, groupID, adminID)
	if err != nil {
		return nil, err
	}
	if !isAdmin {
		return nil, ErrNotGroupAdmin
	}

	req, err := r.client.GroupJoinRequest.
		Query().
		Where(
			groupjoinrequest.IDEQ(requestID),
			groupjoinrequest.GroupIDEQ(groupID),
		).
		Only(ctx)
	if err != nil {
		return nil, err
	}
	if req.Status != groupjoinrequest.StatusPending {
		return nil, ErrJoinRequestNotPending
	}

	return r.client.GroupJoinRequest.
		UpdateOneID(req.ID).
		SetStatus(groupjoinrequest.StatusRejected).
		Save(ctx)
}

// UpdateLastMessage updates the denormalized last-message metadata on a Group.
func (r *Repository) UpdateLastMessage(ctx context.Context, groupID, senderID uuid.UUID, content string, at time.Time) error {
	if groupID == uuid.Nil {
		return ErrInvalidGroupID
	}
	if senderID == uuid.Nil {
		return ErrInvalidUserID
	}

	return r.client.Group.
		UpdateOneID(groupID).
		SetLastMessageContent(content).
		SetLastMessageAt(at).
		SetLastMessageSenderID(senderID).
		Exec(ctx)
}


// RemoveMember removes a user from a group.
// The user must be a member or an error is returned.
func (r *Repository) RemoveMember(ctx context.Context, groupID, userID uuid.UUID) error {
	if groupID == uuid.Nil {
		return ErrInvalidGroupID
	}
	if userID == uuid.Nil {
		return ErrInvalidUserID
	}

	// Check if user is a member
	isMember, err := r.IsMember(ctx, groupID, userID)
	if err != nil {
		return err
	}
	if !isMember {
		return errors.New("user is not a member of this group")
	}

	// Delete the membership
	_, err = r.client.GroupMember.
		Delete().
		Where(
			groupmember.GroupIDEQ(groupID),
			groupmember.UserIDEQ(userID),
		).
		Exec(ctx)

	return err
}

// GetMembers fetches all members of a group.
func (r *Repository) GetMembers(ctx context.Context, groupID uuid.UUID) ([]*ent.GroupMember, error) {
	if groupID == uuid.Nil {
		return nil, ErrInvalidGroupID
	}

	members, err := r.client.GroupMember.
		Query().
		Where(groupmember.GroupIDEQ(groupID)).
		All(ctx)

	if err != nil {
		return nil, err
	}

	return members, nil
}
