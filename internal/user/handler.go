package user

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"chat-v2/internal/auth"
	"chat-v2/internal/domain/ent"
	"chat-v2/internal/middleware"
	"chat-v2/internal/pkg/httpx"
	"chat-v2/internal/pkg/logger"
	"chat-v2/internal/pkg/validator"
)

const (
	accessTokenCookie = "access_token"
	tokenTTL          = 24 * time.Hour
	maxRequestBody    = 1 << 20 // 1 MB
)

type Handler struct {
	userStore  UserStore
	tokenMaker auth.TokenMaker
}

// Consumer-side interface: repository implements it implicitly.
type UserStore interface {
	Create(ctx context.Context, username, passwordHash, email string) (*ent.User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*ent.User, error)
	GetByUsername(ctx context.Context, username string) (*ent.User, error)
	Search(ctx context.Context, query string, limit int) ([]*ent.User, error)
}

func NewHandler(userStore UserStore, tokenMaker auth.TokenMaker) *Handler {
	return &Handler{
		userStore:  userStore,
		tokenMaker: tokenMaker,
	}
}

// Requests

type SignUpRequest struct {
	Username string `json:"username" validate:"required,min=3,max=20,alphanum_underscore"`
	Password string `json:"password" validate:"required,min=8"`
	Email    string `json:"email" validate:"required,email"`
}

type LoginRequest struct {
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required"`
}

// Responses

type AccountResponse struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
	Email    string    `json:"email"`
}

type UserResponse struct {
	ID         uuid.UUID         `json:"id"`
	Username   string            `json:"username"`
	Email      string            `json:"email"`
	Bio        *string           `json:"bio,omitempty"`
	AvatarURL  *string           `json:"avatar_url,omitempty"`
	Interests  []string          `json:"interests,omitempty"`
	Visibility map[string]string `json:"visibility,omitempty"`
	CreatedAt  time.Time         `json:"created_at"`
}

type UserSearchItem struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
}

type UserSearchResponse struct {
	Users []UserSearchItem `json:"users"`
}

type LoginResponse struct {
	Status    string          `json:"status"`
	User      AccountResponse `json:"user"`
	ExpiresAt time.Time       `json:"expires_at"`
}

func toAccountResponse(u *ent.User) AccountResponse {
	return AccountResponse{
		ID:       u.ID,
		Username: u.Username,
		Email:    u.Email,
	}
}

func toUserResponse(u *ent.User) UserResponse {
	return UserResponse{
		ID:         u.ID,
		Username:   u.Username,
		Email:      u.Email,
		Bio:        u.Bio,
		AvatarURL:  u.AvatarURL,
		Interests:  u.Interests,
		Visibility: u.Visibility,
		CreatedAt:  u.CreatedAt,
	}
}

// Shared helpers

func decodeAndValidate[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var req T

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		return req, err
	}

	// Reject multiple JSON values in one request.
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return req, errors.New("multiple JSON values")
		}
		return req, err
	}

	if err := validator.Validate(&req); err != nil {
		return req, err
	}

	return req, nil
}

func setAuthCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     accessTokenCookie,
		Value:    token,
		Path:     "/api/",
		Expires:  expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearAuthCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     accessTokenCookie,
		Value:    "",
		Path:     "/api/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

func writeRequestError(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusBadRequest, "Invalid request payload")
}

// Handlers

func (h *Handler) SignUp() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, err := decodeAndValidate[SignUpRequest](w, r)
		if err != nil {
			writeRequestError(w)
			return
		}

		hashedPassword, err := auth.HashPassword(req.Password)
		if err != nil {
			logger.Error("Failed to hash password",
				"error", err,
				"request_id", middleware.GetRequestID(r.Context()),
			)
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to create user")
			return
		}

		user, err := h.userStore.Create(
			r.Context(),
			req.Username,
			hashedPassword,
			req.Email,
		)
		if err != nil {
			if errors.Is(err, ErrUserExists) {
				httpx.WriteError(w, http.StatusConflict, "Username or email already exists")
				return
			}

			logger.Error("Failed to create user",
				"error", err,
				"request_id", middleware.GetRequestID(r.Context()),
			)
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to create user")
			return
		}

		logger.Info("User created",
			"request_id", middleware.GetRequestID(r.Context()),
			"user_id", user.ID,
		)

		httpx.WriteJSON(w, http.StatusCreated, toAccountResponse(user))
	})
}

func (h *Handler) Login() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, err := decodeAndValidate[LoginRequest](w, r)
		if err != nil {
			writeRequestError(w)
			return
		}

		user, err := h.userStore.GetByUsername(r.Context(), req.Username)
		if err != nil {
			if ent.IsNotFound(err) {
				httpx.WriteError(w, http.StatusUnauthorized, "Invalid username or password")
				return
			}

			logger.Error("Failed to fetch user",
				"error", err,
				"request_id", middleware.GetRequestID(r.Context()),
			)
			httpx.WriteError(w, http.StatusInternalServerError, "Internal server error")
			return
		}

		if !auth.CheckPassword(req.Password, user.PasswordHash) {
			httpx.WriteError(w, http.StatusUnauthorized, "Invalid username or password")
			return
		}

		expiresAt := time.Now().Add(tokenTTL)

		token, err := h.tokenMaker.CreateToken(user.ID, time.Until(expiresAt))
		if err != nil {
			logger.Error("Failed to create token",
				"error", err,
				"request_id", middleware.GetRequestID(r.Context()),
				"user_id", user.ID,
			)
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to create token")
			return
		}

		setAuthCookie(w, token, expiresAt)

		httpx.WriteJSON(w, http.StatusOK, LoginResponse{
			Status:    "Login successful",
			User:      toAccountResponse(user),
			ExpiresAt: expiresAt,
		})
	})
}

func (h *Handler) Logout() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clearAuthCookie(w)

		httpx.WriteJSON(w, http.StatusOK, map[string]string{
			"status": "Logout successful",
		})
	})
}

func (h *Handler) Me() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		user, err := h.userStore.GetByID(r.Context(), userID)
		if err != nil {
			if ent.IsNotFound(err) {
				httpx.WriteError(w, http.StatusNotFound, "User not found")
				return
			}

			logger.Error("Failed to get user",
				"error", err,
				"request_id", middleware.GetRequestID(r.Context()),
				"user_id", userID,
			)
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to get user")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, toUserResponse(user))
	})
}

func (h *Handler) Search() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, ok := auth.MustUserID(w, r)
		if !ok {
			return
		}

		q := strings.TrimSpace(r.URL.Query().Get("q"))

		if q == "" {
			httpx.WriteError(w, http.StatusBadRequest, "q query parameter is required")
			return
		}

		if utf8.RuneCountInString(q) > 20 {
			httpx.WriteError(w, http.StatusBadRequest, "q query parameter is too long")
			return
		}

		for _, c := range q {
			if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '_' {
				httpx.WriteError(w, http.StatusBadRequest, "q contains invalid characters")
				return
			}
		}

		limit := 10

		if l := r.URL.Query().Get("limit"); l != "" {
			v, err := strconv.Atoi(l)
			if err != nil || v < 1 || v > 25 {
				httpx.WriteError(w, http.StatusBadRequest, "Invalid limit")
				return
			}
			limit = v
		}

		users, err := h.userStore.Search(r.Context(), q, limit)
		if err != nil {
			logger.Error("Failed to search users",
				"error", err,
				"request_id", middleware.GetRequestID(r.Context()),
			)
			httpx.WriteError(w, http.StatusInternalServerError, "Failed to search users")
			return
		}

		result := make([]UserSearchItem, len(users))

		for i, u := range users {
			result[i] = UserSearchItem{
				ID:       u.ID,
				Username: u.Username,
			}
		}

		httpx.WriteJSON(w, http.StatusOK, UserSearchResponse{
			Users: result,
		})
	})
}
