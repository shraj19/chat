package user

import (
	"context"
	"errors"
	"maps"
	"time"

	"github.com/google/uuid"

	"chat-v2/internal/domain/ent"
	"chat-v2/internal/domain/ent/user"
	"chat-v2/internal/metrics"
)

var (
	ErrUserExists        = errors.New("user already exists")
	ErrEmptyUpdateInput  = errors.New("empty update input")
	ErrInvalidVisibility = errors.New("invalid visibility settings")
)

type Repository struct {
	client *ent.Client
}

type UpdateProfileInput struct {
	Bio        *string           `json:"bio" validate:"omitempty,max=200"`
	AvatarURL  *string           `json:"avatar_url" validate:"omitempty,url"`
	Interests  *[]string         `json:"interests"`  // *[]string so nil = omit, &[]string{} = clear
	Visibility map[string]string `json:"visibility"` // nil = omit
}

func NewRepository(client *ent.Client) *Repository {
	return &Repository{client: client}
}

func (r *Repository) Create(ctx context.Context, username, passwordHash, email string) (*ent.User, error) {
	start := time.Now()
	u, err := r.client.User.Create().
		SetUsername(username).
		SetPasswordHash(passwordHash).
		SetEmail(email).
		Save(ctx)
	metrics.ObserveDBQuery("create_user", start, err)
	if err != nil {
		if ent.IsConstraintError(err) {
			return nil, ErrUserExists
		}
		return nil, err
	}
	return u, nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*ent.User, error) {
	start := time.Now()
	u, err := r.client.User.Get(ctx, id)
	metrics.ObserveDBQuery("get_user", start, err)
	return u, err
}

func (r *Repository) GetByUsername(ctx context.Context, username string) (*ent.User, error) {
	start := time.Now()
	u, err := r.client.User.Query().
		Where(user.UsernameEQ(username)).
		Only(ctx)
	metrics.ObserveDBQuery("get_user_by_username", start, err)
	return u, err
}

func (r *Repository) GetByEmail(ctx context.Context, email string) (*ent.User, error) {
	start := time.Now()
	u, err := r.client.User.Query().
		Where(user.EmailEQ(email)).
		Only(ctx)
	metrics.ObserveDBQuery("get_user_by_email", start, err)
	return u, err
}

func (r *Repository) Search(ctx context.Context, query string, limit int) ([]*ent.User, error) {
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	start := time.Now()
	users, err := r.client.User.Query().
		Where(user.UsernameHasPrefix(query)).
		Order(ent.Asc(user.FieldUsername)).
		Limit(limit).
		All(ctx)
	metrics.ObserveDBQuery("search_users", start, err)
	return users, err
}

func (r *Repository) GetByIDs(ctx context.Context, ids []uuid.UUID) ([]*ent.User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	start := time.Now()
	users, err := r.client.User.Query().
		Where(user.IDIn(ids...)).
		All(ctx)

	metrics.ObserveDBQuery("get_users_by_ids", start, err)
	return users, err
}

func (r *Repository) UpdateProfile(ctx context.Context, userID uuid.UUID, input UpdateProfileInput) (*ent.User, error) {

	if input.Bio == nil && input.AvatarURL == nil && input.Interests == nil && input.Visibility == nil {
		return nil, ErrEmptyUpdateInput
	}

	start := time.Now()

	tx, err := r.client.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() // safe no-op after Commit()

	upd := tx.User.UpdateOneID(userID)

	if input.Bio != nil {
		if *input.Bio == "" {
			upd.ClearBio()
		} else {
			upd.SetBio(*input.Bio)
		}
	}

	if input.AvatarURL != nil {
		if *input.AvatarURL == "" {
			upd.ClearAvatarURL()
		} else {
			upd.SetAvatarURL(*input.AvatarURL)
		}
	}

	if input.Interests != nil {
		if len(*input.Interests) == 0 {
			upd.ClearInterests()
		} else {
			upd.SetInterests(*input.Interests)
		}
	}

	existing, err := tx.User.Get(ctx, userID)
	if err != nil {
		return nil, err
	}

	if input.Visibility != nil {
		if err := validateVisibility(input.Visibility); err != nil {
			return nil, err
		}

		merged := make(map[string]string, len(existing.Visibility)+len(input.Visibility))
		maps.Copy(merged, existing.Visibility)
		maps.Copy(merged, input.Visibility)
		upd.SetVisibility(merged)
	}

	u, err := upd.Save(ctx)
	if err != nil {
		metrics.ObserveDBQuery("update_user_profile", start, err)
		return nil, err
	}

	metrics.ObserveDBQuery("update_user_profile", start, err)
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return u, nil
}

func validateVisibility(visibility map[string]string) error {
	allowedKeys := map[string]struct{}{
		"avatar":    {},
		"bio":       {},
		"interests": {},
		"online":    {},
	}

	allowedValues := map[string]struct{}{
		"everyone": {},
		"friends":  {},
		"none":     {},
	}

	for key, value := range visibility {
		if _, ok := allowedKeys[key]; !ok {
			return ErrInvalidVisibility
		}

		if _, ok := allowedValues[value]; !ok {
			return ErrInvalidVisibility
		}
	}

	return nil
}
