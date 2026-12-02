package friend

import (
	"context"
	"errors"
	"strings"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/domain/ent/friendrequest"
)

var (
	ErrInvalidUserID     = errors.New("invalid user ID")
	ErrSelfFriendRequest = errors.New("cannot send friend request to self")
	ErrInvalidRequestID  = errors.New("invalid friend request ID")
	ErrRequestNotPending = errors.New("friend request is not pending")
	ErrAlreadyFriends    = errors.New("users are already friends")
	ErrInvalidSource     = errors.New("invalid source")
	// ErrUnauthorized is returned when a user attempts to act on a request
	// that belongs to another user (e.g. accepting someone else's request).
	ErrUnauthorized = errors.New("not authorized to perform this action")
)

type Repository struct {
	client *ent.Client
}

func NewRepository(client *ent.Client) *Repository {
	return &Repository{
		client: client,
	}
}

// CreateRequest creates a pending friend request from fromUserID to toUserID.
// If a pending request already exists between the two users, it returns the existing request.
// If they are already friends, it returns ErrAlreadyFriends.
func (r *Repository) CreateRequest(
	ctx context.Context,
	fromUserID, toUserID uuid.UUID,
	source string,
) (*ent.FriendRequest, error) {
	if fromUserID == uuid.Nil || toUserID == uuid.Nil {
		return nil, ErrInvalidUserID
	}
	if fromUserID == toUserID {
		return nil, ErrSelfFriendRequest
	}

	// Validate source BEFORE hitting the database (or touching r.client)
	src := friendrequest.DefaultSource
	if trimmed := strings.TrimSpace(source); trimmed != "" {
		src = friendrequest.Source(strings.ToLower(trimmed))
		if err := friendrequest.SourceValidator(src); err != nil {
			return nil, ErrInvalidSource
		}
	}

	// Now safe to query DB
	existing, err := r.client.FriendRequest.
		Query().
		Where(
			friendrequest.Or(
				friendrequest.And(
					friendrequest.FromUserIDEQ(fromUserID),
					friendrequest.ToUserIDEQ(toUserID),
				),
				friendrequest.And(
					friendrequest.FromUserIDEQ(toUserID),
					friendrequest.ToUserIDEQ(fromUserID),
				),
			),
			friendrequest.StatusIn(
				friendrequest.StatusPending,
				friendrequest.StatusAccepted,
			),
		).
		First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return nil, err
	}
	if err == nil && existing != nil {
		if existing.Status == friendrequest.StatusAccepted {
			return nil, ErrAlreadyFriends
		}
		return existing, nil
	}

	return r.client.FriendRequest.
		Create().
		SetFromUserID(fromUserID).
		SetToUserID(toUserID).
		SetStatus(friendrequest.StatusPending).
		SetSource(src).
		Save(ctx)
}

// AcceptRequest marks a pending friend request as accepted.
// Only the intended recipient (req.ToUserID == userID) may accept.
// The transition is atomic: a single conditional UPDATE flips the status only
// when the request is still pending and addressed to this user, so at most one
// concurrent accept/reject can succeed. Returns ErrUnauthorized if another
// user attempts to accept, ErrRequestNotPending if it is no longer pending.
func (r *Repository) AcceptRequest(
	ctx context.Context,
	requestID uuid.UUID,
	userID uuid.UUID,
) (*ent.FriendRequest, error) {
	if requestID == uuid.Nil {
		return nil, ErrInvalidRequestID
	}
	if userID == uuid.Nil {
		return nil, ErrInvalidUserID
	}

	// Atomic conditional transition: only one caller can flip pending->accepted.
	req, err := r.client.FriendRequest.
		UpdateOneID(requestID).
		SetStatus(friendrequest.StatusAccepted).
		Where(
			friendrequest.StatusEQ(friendrequest.StatusPending),
			friendrequest.ToUserIDEQ(userID),
		).
		Save(ctx)
	if err == nil {
		return req, nil
	}

	// Zero rows matched the conditional update. Diagnose why so the handler can
	// return the correct status code.
	existing, qerr := r.client.FriendRequest.
		Query().
		Where(friendrequest.IDEQ(requestID)).
		Only(ctx)
	if qerr != nil {
		return nil, qerr
	}

	switch {
	case existing.Status != friendrequest.StatusPending:
		return nil, ErrRequestNotPending
	case existing.ToUserID != userID:
		return nil, ErrUnauthorized
	default:
		return nil, err
	}
}

// RejectRequest marks a pending friend request as rejected.
// Only the intended recipient (req.ToUserID == userID) may reject.
// The transition is atomic: a single conditional UPDATE flips the status only
// when the request is still pending and addressed to this user, so at most one
// concurrent accept/reject can succeed. Returns ErrUnauthorized if another
// user attempts to reject, ErrRequestNotPending if it is no longer pending.
func (r *Repository) RejectRequest(
	ctx context.Context,
	requestID uuid.UUID,
	userID uuid.UUID,
) (*ent.FriendRequest, error) {
	if requestID == uuid.Nil {
		return nil, ErrInvalidRequestID
	}
	if userID == uuid.Nil {
		return nil, ErrInvalidUserID
	}

	// Atomic conditional transition: only one caller can flip pending->rejected.
	req, err := r.client.FriendRequest.
		UpdateOneID(requestID).
		SetStatus(friendrequest.StatusRejected).
		Where(
			friendrequest.StatusEQ(friendrequest.StatusPending),
			friendrequest.ToUserIDEQ(userID),
		).
		Save(ctx)
	if err == nil {
		return req, nil
	}

	// Zero rows matched the conditional update. Diagnose why so the handler can
	// return the correct status code.
	existing, qerr := r.client.FriendRequest.
		Query().
		Where(friendrequest.IDEQ(requestID)).
		Only(ctx)
	if qerr != nil {
		return nil, qerr
	}

	switch {
	case existing.Status != friendrequest.StatusPending:
		return nil, ErrRequestNotPending
	case existing.ToUserID != userID:
		return nil, ErrUnauthorized
	default:
		return nil, err
	}
}

// ListPending returns all incoming pending friend requests for userID, newest first.
func (r *Repository) ListPending(
	ctx context.Context,
	userID uuid.UUID,
) ([]*ent.FriendRequest, error) {
	if userID == uuid.Nil {
		return nil, ErrInvalidUserID
	}

	return r.client.FriendRequest.
		Query().
		Where(
			friendrequest.ToUserIDEQ(userID),
			friendrequest.StatusEQ(friendrequest.StatusPending),
		).
		WithFromUser().
		Order(
			friendrequest.ByCreatedAt(sql.OrderDesc()),
		).
		All(ctx)
}

// ListFriends returns all mutual friends (*ent.User) of userID.
func (r *Repository) ListFriends(
	ctx context.Context,
	userID uuid.UUID,
) ([]*ent.User, error) {
	if userID == uuid.Nil {
		return nil, ErrInvalidUserID
	}

	accepted, err := r.client.FriendRequest.
		Query().
		Where(
			friendrequest.StatusEQ(friendrequest.StatusAccepted),
			friendrequest.Or(
				friendrequest.FromUserIDEQ(userID),
				friendrequest.ToUserIDEQ(userID),
			),
		).
		WithFromUser().
		WithToUser().
		Order(
			friendrequest.ByCreatedAt(sql.OrderDesc()),
		).
		All(ctx)
	if err != nil {
		return nil, err
	}

	friends := make([]*ent.User, 0, len(accepted))
	for _, req := range accepted {
		if req.FromUserID == userID && req.Edges.ToUser != nil {
			friends = append(friends, req.Edges.ToUser)
		} else if req.ToUserID == userID && req.Edges.FromUser != nil {
			friends = append(friends, req.Edges.FromUser)
		}
	}

	return friends, nil
}
