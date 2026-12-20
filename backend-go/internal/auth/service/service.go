package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"time"

	"lefit/backend/internal/auth/dto"
	"lefit/backend/internal/auth/model"
	"lefit/backend/internal/auth/password"
	refreshrepo "lefit/backend/internal/auth/repository"
	"lefit/backend/internal/auth/token"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/terms"
	usermodel "lefit/backend/internal/user/model"
	userrepo "lefit/backend/internal/user/repository"
)

type UserRepository interface {
	CreateRegistered(ctx context.Context, user *usermodel.User, confirmations terms.Versions) error
	Pending(context.Context, uint64) (terms.Versions, error)
	FindByUsernameOrEmail(ctx context.Context, identifier string) (*usermodel.User, error)
	FindByUsername(ctx context.Context, username string) (*usermodel.User, error)
	FindByID(ctx context.Context, id uint64) (*usermodel.User, error)
	AddRole(ctx context.Context, userID uint64, roleCode string) error
}

type RefreshRepository interface {
	Create(ctx context.Context, token *model.RefreshToken) error
	FindByHash(ctx context.Context, hash string) (*model.RefreshToken, error)
	Rotate(ctx context.Context, oldID uint64, newToken *model.RefreshToken) error
	RevokeByID(ctx context.Context, id uint64, now time.Time) error
	RevokeAllForUser(ctx context.Context, userID uint64, now time.Time) error
}

type Service struct {
	users         UserRepository
	refreshTokens RefreshRepository
	accessTokens  *token.Manager
	refreshTTL    time.Duration
	dummyHash     string
	bcryptCost    int
	log           *slog.Logger
	now           func() time.Time
}

func New(
	users UserRepository,
	refreshTokens RefreshRepository,
	accessTokens *token.Manager,
	refreshTTL time.Duration,
	bcryptCost int,
	log *slog.Logger,
) *Service {
	if log == nil {
		log = slog.Default()
	}
	dummy, _ := password.Hash("unused-account-placeholder", bcryptCost)
	return &Service{
		dummyHash:     dummy,
		users:         users,
		refreshTokens: refreshTokens,
		accessTokens:  accessTokens,
		refreshTTL:    refreshTTL,
		bcryptCost:    bcryptCost,
		log:           log,
		now:           time.Now,
	}
}

func (s *Service) Register(ctx context.Context, req dto.RegisterRequest) (*dto.UserView, error) {
	if err := terms.Current().Check(req.Confirmations); err != nil {
		return nil, err
	}
	hash, err := password.Hash(req.Password, s.bcryptCost)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	user := &usermodel.User{
		Username:     strings.TrimSpace(req.Username),
		Email:        strings.ToLower(strings.TrimSpace(req.Email)),
		PasswordHash: hash,
		Status:       usermodel.StatusActive,
	}
	if err := s.users.CreateRegistered(ctx, user, req.Confirmations); err != nil {
		var duplicate *userrepo.DuplicateError
		if errors.As(err, &duplicate) {
			return nil, apperr.ErrRegistrationConflict
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return toUserView(user), nil
}

func (s *Service) Login(ctx context.Context, req dto.LoginRequest) (*dto.LoginResult, error) {
	user, err := s.users.FindByUsernameOrEmail(ctx, strings.TrimSpace(req.UsernameOrEmail))
	if errors.Is(err, userrepo.ErrNotFound) {
		password.Verify(s.dummyHash, req.Password)
		return nil, apperr.ErrInvalidCredentials
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if !password.Verify(user.PasswordHash, req.Password) {
		return nil, apperr.ErrInvalidCredentials
	}
	if user.Status != usermodel.StatusActive {
		return nil, apperr.ErrInvalidCredentials
	}

	now := s.now()
	view, err := s.sessionUser(ctx, user)
	if err != nil {
		return nil, err
	}
	raw, refreshToken, err := s.newRefreshToken(user.ID, now)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if err := s.refreshTokens.Create(ctx, refreshToken); err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	accessToken, expiresAt, err := s.accessTokens.Issue(user.ID, user.RoleCode(), now)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return &dto.LoginResult{
		AccessToken:      accessToken,
		ExpiresIn:        int64(expiresAt.Sub(now) / time.Second),
		RefreshToken:     raw,
		RefreshExpiresAt: refreshToken.ExpiresAt,
		User:             view,
	}, nil
}

func (s *Service) Refresh(ctx context.Context, rawToken string) (*dto.RefreshResult, error) {
	if rawToken == "" {
		return nil, apperr.ErrRefreshInvalid
	}
	stored, err := s.refreshTokens.FindByHash(ctx, hashToken(rawToken))
	if errors.Is(err, refreshrepo.ErrNotFound) {
		return nil, apperr.ErrRefreshInvalid
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}

	now := s.now()
	if stored.RevokedAt != nil {
		s.revokeAll(ctx, stored.UserID, now)
		return nil, apperr.ErrRefreshReused
	}
	if !now.Before(stored.ExpiresAt) {
		if err := s.refreshTokens.RevokeByID(ctx, stored.ID, now); err != nil {
			s.log.Error("revoke expired refresh token", "error", err, "token_id", stored.ID)
		}
		return nil, apperr.ErrRefreshInvalid
	}

	user, err := s.users.FindByID(ctx, stored.UserID)
	if errors.Is(err, userrepo.ErrNotFound) {
		return nil, apperr.ErrRefreshInvalid
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if user.Status != usermodel.StatusActive {
		s.revokeAll(ctx, user.ID, now)
		return nil, apperr.ErrAccountDisabled
	}

	view, err := s.sessionUser(ctx, user)
	if err != nil {
		return nil, err
	}
	raw, next, err := s.newRefreshToken(user.ID, now)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	if err := s.refreshTokens.Rotate(ctx, stored.ID, next); err != nil {
		if errors.Is(err, refreshrepo.ErrAlreadyRevoked) {
			s.revokeAll(ctx, user.ID, now)
			return nil, apperr.ErrRefreshReused
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}

	accessToken, expiresAt, err := s.accessTokens.Issue(user.ID, user.RoleCode(), now)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return &dto.RefreshResult{
		AccessToken:      accessToken,
		ExpiresIn:        int64(expiresAt.Sub(now) / time.Second),
		RefreshToken:     raw,
		RefreshExpiresAt: next.ExpiresAt,
		User:             view,
	}, nil
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	stored, err := s.refreshTokens.FindByHash(ctx, hashToken(rawToken))
	if errors.Is(err, refreshrepo.ErrNotFound) {
		return nil
	}
	if err != nil {
		return apperr.ErrInternal.WithCause(err)
	}
	if stored.RevokedAt == nil {
		if err := s.refreshTokens.RevokeByID(ctx, stored.ID, s.now()); err != nil {
			return apperr.ErrInternal.WithCause(err)
		}
	}
	return nil
}

func (s *Service) newRefreshToken(userID uint64, now time.Time) (string, *model.RefreshToken, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, err
	}
	raw := base64.RawURLEncoding.EncodeToString(buf)
	return raw, &model.RefreshToken{
		UserID:    userID,
		TokenHash: hashToken(raw),
		ExpiresAt: now.Add(s.refreshTTL),
		CreatedAt: now,
	}, nil
}

func (s *Service) revokeAll(ctx context.Context, userID uint64, now time.Time) {
	if err := s.refreshTokens.RevokeAllForUser(ctx, userID, now); err != nil {
		s.log.Error("revoke refresh token family", "error", err, "user_id", userID)
	}
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Service) sessionUser(ctx context.Context, user *usermodel.User) (*dto.UserView, error) {
	view := toUserView(user)
	if view.Role == "USER" {
		pending, err := s.users.Pending(ctx, user.ID)
		if err != nil {
			return nil, apperr.ErrInternal.WithCause(err)
		}
		view.Pending = pending
	}
	return view, nil
}

func toUserView(user *usermodel.User) *dto.UserView {
	return &dto.UserView{
		ID:       user.ID,
		Username: user.Username,
		Email:    user.Email,
		Role:     user.RoleCode(),
	}
}
