package group

import (
	"context"
	"errors"
	"strings"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/domain/ent/group"
	"chat-v2/internal/domain/ent/groupmember"
)

var (
	ErrInvalidGroupName = errors.New("invalid group name")
	ErrInvalidOwnerID   = errors.New("invalid owner ID")
	ErrInvalidGroupID   = errors.New("invalid group ID")
	ErrInvalidUserID    = errors.New("invalid user ID")
	ErrInvalidRole      = errors.New("invalid member role")
)

type Repository struct {
	client *ent.Client
}

func NewRepository(client *ent.Client) *Repository {
	return &Repository{
		client: client,
	}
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
