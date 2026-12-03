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
	"chat-v2/internal/domain/ent/groupjoinrequest"
	"chat-v2/internal/domain/ent/groupmember"
	entmsg "chat-v2/internal/domain/ent/message"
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
	ErrOwnerCannotLeave      = errors.New("owner must transfer ownership before leaving")
	ErrNotGroupOwner         = errors.New("user is not the group owner")
	ErrNotGroupMember        = errors.New("user is not a member of this group")
	ErrCannotKickOwner       = errors.New("cannot kick the group owner")
	ErrCannotKickAdmin       = errors.New("admins cannot kick other admins")
	ErrCannotPromoteAdmin    = errors.New("only the owner can promote to admin")
	ErrCannotDemoteOwner     = errors.New("cannot demote the group owner")
	ErrGroupNotEmpty         = errors.New("group has members; transfer or delete first")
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
	if groupType != group.TypePublic && groupType != group.TypePrivate {
		return nil, false, errors.New("invalid group type")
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
		SetType(groupType).
		SetMemberCount(1)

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
		SetRole(groupmember.RoleOwner).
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

// AddMember adds a user to a group with the specified role (defaults to "member")
// and increments member_count atomically. If the user is already a member, it returns
// the existing membership record without modifying member_count.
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

	existing, err := r.getMember(ctx, r.client.GroupMember, groupID, userID)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, ErrNotGroupMember) {
		return nil, err
	}

	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, err
	}

	member, err := tx.GroupMember.
		Create().
		SetGroupID(groupID).
		SetUserID(userID).
		SetRole(memberRole).
		Save(ctx)
	if err != nil {
		_ = tx.Rollback()
		// Handle concurrent duplicate membership gracefully.
		if ent.IsConstraintError(err) {
			if existing, qErr := r.getMember(ctx, r.client.GroupMember, groupID, userID); qErr == nil {
				return existing, nil
			}
		}
		return nil, err
	}

	if err := tx.Group.UpdateOneID(groupID).AddMemberCount(1).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return member, nil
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

// IsAdmin checks whether userID is an owner or admin of groupID.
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
			groupmember.RoleIn(groupmember.RoleOwner, groupmember.RoleAdmin),
		).
		Exist(ctx)
}

func (r *Repository) getMember(ctx context.Context, mc *ent.GroupMemberClient, groupID, userID uuid.UUID) (*ent.GroupMember, error) {
	m, err := mc.
		Query().
		Where(
			groupmember.GroupIDEQ(groupID),
			groupmember.UserIDEQ(userID),
		).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, ErrNotGroupMember
		}
		return nil, err
	}
	return m, nil
}

// GetRole returns userID's role within groupID, or ErrNotGroupMember if not a member.
func (r *Repository) GetRole(ctx context.Context, groupID, userID uuid.UUID) (groupmember.Role, error) {
	if groupID == uuid.Nil {
		return "", ErrInvalidGroupID
	}
	if userID == uuid.Nil {
		return "", ErrInvalidUserID
	}

	m, err := r.getMember(ctx, r.client.GroupMember, groupID, userID)
	if err != nil {
		return "", err
	}
	return m.Role, nil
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

	// Update request status with audit fields
	_, err = tx.GroupJoinRequest.
		UpdateOneID(req.ID).
		SetStatus(groupjoinrequest.StatusAccepted).
		SetHandledBy(adminID).
		SetHandledAt(time.Now()).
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

	if err := tx.Group.UpdateOneID(groupID).AddMemberCount(1).Exec(ctx); err != nil {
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
		SetHandledBy(adminID).
		SetHandledAt(time.Now()).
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


// LeaveGroup removes a non-owner member from a group and decrements member_count.
// Returns ErrOwnerCannotLeave if the group owner attempts to leave without transferring ownership.
func (r *Repository) LeaveGroup(ctx context.Context, groupID, userID uuid.UUID) error {
	if groupID == uuid.Nil {
		return ErrInvalidGroupID
	}
	if userID == uuid.Nil {
		return ErrInvalidUserID
	}

	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}

	grp, err := tx.Group.Get(ctx, groupID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	member, err := r.getMember(ctx, tx.GroupMember, groupID, userID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	if member.Role == groupmember.RoleOwner || grp.OwnerID == userID {
		_ = tx.Rollback()
		return ErrOwnerCannotLeave
	}

	if err := tx.GroupMember.DeleteOneID(member.ID).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := tx.Group.UpdateOneID(groupID).AddMemberCount(-1).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}

// RemoveMember is an alias for LeaveGroup kept for compatibility.
func (r *Repository) RemoveMember(ctx context.Context, groupID, userID uuid.UUID) error {
	return r.LeaveGroup(ctx, groupID, userID)
}

// TransferOwnership transfers ownership from currentOwnerID to newOwnerID (who must be a member).
// Demotes the previous owner to admin and promotes the new owner to owner inside a transaction.
func (r *Repository) TransferOwnership(ctx context.Context, groupID, currentOwnerID, newOwnerID uuid.UUID) error {
	if groupID == uuid.Nil {
		return ErrInvalidGroupID
	}
	if currentOwnerID == uuid.Nil || newOwnerID == uuid.Nil {
		return ErrInvalidUserID
	}

	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}

	grp, err := tx.Group.Get(ctx, groupID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	currentMember, err := r.getMember(ctx, tx.GroupMember, groupID, currentOwnerID)
	if err != nil {
		_ = tx.Rollback()
		if errors.Is(err, ErrNotGroupMember) {
			return ErrNotGroupOwner
		}
		return err
	}
	if grp.OwnerID != currentOwnerID || currentMember.Role != groupmember.RoleOwner {
		_ = tx.Rollback()
		return ErrNotGroupOwner
	}

	if currentOwnerID == newOwnerID {
		_ = tx.Rollback()
		return nil
	}

	newMember, err := r.getMember(ctx, tx.GroupMember, groupID, newOwnerID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := tx.Group.UpdateOneID(groupID).SetOwnerID(newOwnerID).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.GroupMember.UpdateOneID(currentMember.ID).SetRole(groupmember.RoleAdmin).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.GroupMember.UpdateOneID(newMember.ID).SetRole(groupmember.RoleOwner).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}

// PromoteToAdmin promotes a group member to admin. Only the group owner may promote.
func (r *Repository) PromoteToAdmin(ctx context.Context, groupID, actorID, targetID uuid.UUID) (*ent.GroupMember, error) {
	if groupID == uuid.Nil {
		return nil, ErrInvalidGroupID
	}
	if actorID == uuid.Nil || targetID == uuid.Nil {
		return nil, ErrInvalidUserID
	}

	actor, err := r.getMember(ctx, r.client.GroupMember, groupID, actorID)
	if err != nil {
		if errors.Is(err, ErrNotGroupMember) {
			return nil, ErrCannotPromoteAdmin
		}
		return nil, err
	}
	if actor.Role != groupmember.RoleOwner {
		return nil, ErrCannotPromoteAdmin
	}

	target, err := r.getMember(ctx, r.client.GroupMember, groupID, targetID)
	if err != nil {
		return nil, err
	}
	if target.Role == groupmember.RoleOwner {
		return nil, ErrInvalidRole
	}
	if target.Role == groupmember.RoleAdmin {
		return target, nil
	}

	return r.client.GroupMember.
		UpdateOneID(target.ID).
		SetRole(groupmember.RoleAdmin).
		Save(ctx)
}

// DemoteToMember demotes a group admin to regular member. Only the group owner may demote.
func (r *Repository) DemoteToMember(ctx context.Context, groupID, actorID, targetID uuid.UUID) (*ent.GroupMember, error) {
	if groupID == uuid.Nil {
		return nil, ErrInvalidGroupID
	}
	if actorID == uuid.Nil || targetID == uuid.Nil {
		return nil, ErrInvalidUserID
	}

	actor, err := r.getMember(ctx, r.client.GroupMember, groupID, actorID)
	if err != nil {
		if errors.Is(err, ErrNotGroupMember) {
			return nil, ErrNotGroupOwner
		}
		return nil, err
	}
	if actor.Role != groupmember.RoleOwner {
		return nil, ErrNotGroupOwner
	}

	target, err := r.getMember(ctx, r.client.GroupMember, groupID, targetID)
	if err != nil {
		return nil, err
	}
	if target.Role == groupmember.RoleOwner {
		return nil, ErrCannotDemoteOwner
	}
	if target.Role == groupmember.RoleMember {
		return target, nil
	}

	return r.client.GroupMember.
		UpdateOneID(target.ID).
		SetRole(groupmember.RoleMember).
		Save(ctx)
}

// KickMember removes targetID from the group and decrements member_count.
// Owners can kick admins and members (not themselves); admins can kick members only.
func (r *Repository) KickMember(ctx context.Context, groupID, actorID, targetID uuid.UUID) error {
	if groupID == uuid.Nil {
		return ErrInvalidGroupID
	}
	if actorID == uuid.Nil || targetID == uuid.Nil {
		return ErrInvalidUserID
	}

	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}

	actor, err := r.getMember(ctx, tx.GroupMember, groupID, actorID)
	if err != nil {
		_ = tx.Rollback()
		if errors.Is(err, ErrNotGroupMember) {
			return ErrNotGroupAdmin
		}
		return err
	}
	if actor.Role != groupmember.RoleOwner && actor.Role != groupmember.RoleAdmin {
		_ = tx.Rollback()
		return ErrNotGroupAdmin
	}

	target, err := r.getMember(ctx, tx.GroupMember, groupID, targetID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if target.Role == groupmember.RoleOwner {
		_ = tx.Rollback()
		return ErrCannotKickOwner
	}
	if actor.Role == groupmember.RoleAdmin && target.Role == groupmember.RoleAdmin {
		_ = tx.Rollback()
		return ErrCannotKickAdmin
	}

	if err := tx.GroupMember.DeleteOneID(target.ID).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := tx.Group.UpdateOneID(groupID).AddMemberCount(-1).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
}

// DeleteGroup hard-deletes a group, its join requests, and its memberships inside a transaction.
// Only the group owner may delete the group.
func (r *Repository) DeleteGroup(ctx context.Context, groupID, ownerID uuid.UUID) error {
	if groupID == uuid.Nil {
		return ErrInvalidGroupID
	}
	if ownerID == uuid.Nil {
		return ErrInvalidOwnerID
	}

	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}

	grp, err := tx.Group.Get(ctx, groupID)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if grp.OwnerID != ownerID {
		_ = tx.Rollback()
		return ErrNotGroupOwner
	}

	if _, err := tx.GroupJoinRequest.Delete().Where(groupjoinrequest.GroupIDEQ(groupID)).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.GroupMember.Delete().Where(groupmember.GroupIDEQ(groupID)).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Message.Delete().Where(entmsg.GroupIDEQ(groupID)).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Group.DeleteOneID(groupID).Exec(ctx); err != nil {
		_ = tx.Rollback()
		return err
	}

	return tx.Commit()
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
