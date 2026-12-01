package dm

import (
	"context"
	"errors"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/domain/ent/directconversation"
)

var (
	ErrInvalidParticipants = errors.New("invalid participants for DM")
	ErrInvalidUserID       = errors.New("invalid user ID")
	ErrInvalidDMID         = errors.New("invalid DM ID")
	ErrInvalidMessageID    = errors.New("invalid message ID")
)

type Repository struct {
	client *ent.Client
}

func NewRepository(client *ent.Client) *Repository {
	return &Repository{
		client: client,
	}
}

// GetOrCreateDM retrieves an existing direct conversation between two users or creates a new one if it doesn't exist.
// It ensures that the user IDs are valid and distinct, and normalizes their order to maintain uniqueness.
// Returns the direct conversation, a boolean indicating if it was created, and an error if any.
func (r *Repository) GetOrCreateDM(
	ctx context.Context,
	userA, userB uuid.UUID,
) (*ent.DirectConversation, bool, error) {

	if userA == uuid.Nil || userB == uuid.Nil || userA == userB {
		return nil, false, ErrInvalidParticipants
	}

	// Normalize ordering
	u1, u2 := userA, userB
	if u1.String() > u2.String() {
		u1, u2 = u2, u1
	}

	// Try creating first
	dm, err := r.client.DirectConversation.
		Create().
		SetChatType(directconversation.ChatTypeDm).
		SetUser1ID(u1).
		SetUser2ID(u2).
		Save(ctx)

	if err == nil {
		return dm, true, nil
	}

	// Handle unique constraint violation
	if ent.IsConstraintError(err) {
		existing, queryErr := r.client.DirectConversation.
			Query().
			Where(
				directconversation.ChatTypeEQ(directconversation.ChatTypeDm),
				directconversation.User1IDEQ(u1),
				directconversation.User2IDEQ(u2),
			).
			Only(ctx)

		if queryErr != nil {
			return nil, false, queryErr
		}

		return existing, false, nil
	}

	return nil, false, err
}

func (r *Repository) ListByUserID(
	ctx context.Context,
	userID uuid.UUID,
) ([]*ent.DirectConversation, error) {

	if userID == uuid.Nil {
		return nil, ErrInvalidUserID
	}

	return r.client.DirectConversation.
		Query().
		Where(
			directconversation.Or(
				directconversation.User1IDEQ(userID),
				directconversation.User2IDEQ(userID),
			),
		).
		WithUser1().
		WithUser2().
		Order(
			directconversation.ByLastMessageAt(sql.OrderDesc(), sql.OrderNullsLast()),
			directconversation.ByCreatedAt(sql.OrderDesc()),
		).
		All(ctx)
}

func (r *Repository) GetParticipants(ctx context.Context, dmID uuid.UUID) ([]uuid.UUID, error) {
	if dmID == uuid.Nil {
		return nil, ErrInvalidDMID
	}

	dm, err := r.client.DirectConversation.
		Query().
		Where(directconversation.IDEQ(dmID)).
		Only(ctx)

	if err != nil {
		return nil, err
	}

	return []uuid.UUID{dm.User1ID, dm.User2ID}, nil
}

func (r *Repository) IsParticipant(ctx context.Context, dmID, userID uuid.UUID) (bool, error) {
	if userID == uuid.Nil {
		return false, ErrInvalidUserID
	}

	dm, err := r.client.DirectConversation.
		Query().
		Where(directconversation.IDEQ(dmID)).
		Only(ctx)

	if err != nil {
		return false, err
	}

	if dm.User1ID == userID || dm.User2ID == userID {
		return true, nil
	}

	return false, nil
}

func (r *Repository) ConvertToDM(ctx context.Context, dmID uuid.UUID) (*ent.DirectConversation, error) {
	if dmID == uuid.Nil {
		return nil, ErrInvalidDMID
	}

	dm, err := r.client.DirectConversation.
		UpdateOneID(dmID).
		SetChatType(directconversation.ChatTypeDm).
		SetConvertedToDm(true).
		ClearExpiresAt().
		Save(ctx)

	return dm, err
}

// UpdateLastMessage updates the denormalized last-message metadata on a DirectConversation.
func (r *Repository) UpdateLastMessage(ctx context.Context, dmID, senderID uuid.UUID, content string, at time.Time) error {
	if dmID == uuid.Nil {
		return ErrInvalidDMID
	}
	if senderID == uuid.Nil {
		return ErrInvalidUserID
	}

	return r.client.DirectConversation.
		UpdateOneID(dmID).
		SetLastMessageContent(content).
		SetLastMessageAt(at).
		SetLastMessageSenderID(senderID).
		Exec(ctx)
}
