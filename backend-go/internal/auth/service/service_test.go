package service

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"lefit/backend/internal/auth/dto"
	"lefit/backend/internal/auth/password"
	"lefit/backend/internal/auth/token"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/terms"
	"lefit/backend/internal/testsupport/authfake"
	usermodel "lefit/backend/internal/user/model"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func newTestService(t *testing.T) (*Service, *authfake.UserRepo, *authfake.RefreshRepo, *time.Time) {
	t.Helper()
	users := authfake.NewUserRepo()
	refreshes := authfake.NewRefreshRepo()
	clock := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	svc := New(
		users,
		refreshes,
		token.NewManager(testSecret, 15*time.Minute),
		time.Hour,
		bcrypt.MinCost,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	svc.now = func() time.Time { return clock }
	return svc, users, refreshes, &clock
}

func registerUser(t *testing.T, svc *Service, username, email string) *dto.UserView {
	t.Helper()
	view, err := svc.Register(context.Background(), dto.RegisterRequest{
		Confirmations: terms.Current(),
		Username:      username,
		Email:         email,
		Password:      "password123",
	})
	require.NoError(t, err)
	return view
}

func loginUser(t *testing.T, svc *Service, username string) *dto.LoginResult {
	t.Helper()
	result, err := svc.Login(context.Background(), dto.LoginRequest{
		UsernameOrEmail: username,
		Password:        "password123",
	})
	require.NoError(t, err)
	return result
}

func requireAppError(t *testing.T, err error, key string, code int) {
	t.Helper()
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, key, appErr.Key)
	require.Equal(t, code, appErr.Code)
}

func TestRegisterAssignsUserRoleAndHashesPassword(t *testing.T) {
	svc, users, _, _ := newTestService(t)

	view := registerUser(t, svc, "alice", "Alice@Example.com")

	require.Equal(t, "USER", view.Role)
	require.Equal(t, "alice@example.com", view.Email)
	stored, err := users.FindByID(context.Background(), view.ID)
	require.NoError(t, err)
	require.NotEqual(t, "password123", stored.PasswordHash)
	require.True(t, password.Verify(stored.PasswordHash, "password123"))
	require.Equal(t, usermodel.StatusActive, stored.Status)
}

func TestRegisterRejectsDuplicateUsername(t *testing.T) {
	svc, _, _, _ := newTestService(t)
	registerUser(t, svc, "alice", "alice@example.com")

	_, err := svc.Register(context.Background(), dto.RegisterRequest{
		Confirmations: terms.Current(),
		Username:      "alice",
		Email:         "other@example.com",
		Password:      "password123",
	})

	requireAppError(t, err, "AUTH_REGISTRATION_CONFLICT", 1017)
}

func TestRegisterRejectsDuplicateEmail(t *testing.T) {
	svc, _, _, _ := newTestService(t)
	registerUser(t, svc, "alice", "alice@example.com")

	_, err := svc.Register(context.Background(), dto.RegisterRequest{
		Confirmations: terms.Current(),
		Username:      "bob",
		Email:         "ALICE@example.com",
		Password:      "password123",
	})

	requireAppError(t, err, "AUTH_REGISTRATION_CONFLICT", 1017)
}

func TestLoginReturnsAccessAndRefreshTokens(t *testing.T) {
	svc, _, refreshes, _ := newTestService(t)
	registerUser(t, svc, "alice", "alice@example.com")

	result := loginUser(t, svc, "alice")

	require.Equal(t, 3, len(strings.Split(result.AccessToken, ".")))
	require.Equal(t, int64(900), result.ExpiresIn)
	require.NotEmpty(t, result.RefreshToken)
	require.Equal(t, "USER", result.User.Role)

	tokens := refreshes.All()
	require.Len(t, tokens, 1)
	require.Len(t, tokens[0].TokenHash, 64)
	require.NotEqual(t, result.RefreshToken, tokens[0].TokenHash)
}

func TestLoginAcceptsEmailIdentifier(t *testing.T) {
	svc, _, _, _ := newTestService(t)
	registerUser(t, svc, "alice", "alice@example.com")

	result, err := svc.Login(context.Background(), dto.LoginRequest{
		UsernameOrEmail: "alice@example.com",
		Password:        "password123",
	})

	require.NoError(t, err)
	require.Equal(t, "alice", result.User.Username)
}

func TestLoginRejectsWrongPassword(t *testing.T) {
	svc, _, _, _ := newTestService(t)
	registerUser(t, svc, "alice", "alice@example.com")

	_, err := svc.Login(context.Background(), dto.LoginRequest{
		UsernameOrEmail: "alice",
		Password:        "wrong-password",
	})

	requireAppError(t, err, "AUTH_INVALID_CREDENTIALS", 1002)
}

func TestLoginRejectsUnknownUser(t *testing.T) {
	svc, _, _, _ := newTestService(t)

	_, err := svc.Login(context.Background(), dto.LoginRequest{
		UsernameOrEmail: "nobody",
		Password:        "password123",
	})

	requireAppError(t, err, "AUTH_INVALID_CREDENTIALS", 1002)
}

func TestLoginRejectsDisabledUser(t *testing.T) {
	svc, users, _, _ := newTestService(t)
	view := registerUser(t, svc, "alice", "alice@example.com")
	users.SetStatus(view.ID, usermodel.StatusDisabled)

	_, err := svc.Login(context.Background(), dto.LoginRequest{
		UsernameOrEmail: "alice",
		Password:        "password123",
	})

	requireAppError(t, err, "AUTH_INVALID_CREDENTIALS", 1002)
}

func TestRefreshRotatesToken(t *testing.T) {
	svc, _, refreshes, _ := newTestService(t)
	registerUser(t, svc, "alice", "alice@example.com")
	login := loginUser(t, svc, "alice")

	refreshed, err := svc.Refresh(context.Background(), login.RefreshToken)

	require.NoError(t, err)
	require.NotEqual(t, login.RefreshToken, refreshed.RefreshToken)
	require.Equal(t, int64(900), refreshed.ExpiresIn)
	require.Equal(t, 1, refreshes.ActiveCount(login.User.ID))

	revoked := 0
	for _, tok := range refreshes.All() {
		if tok.RevokedAt != nil {
			revoked++
			require.NotNil(t, tok.ReplacedBy)
		}
	}
	require.Equal(t, 1, revoked)
}

func TestRefreshReuseRevokesWholeFamily(t *testing.T) {
	svc, _, refreshes, _ := newTestService(t)
	registerUser(t, svc, "alice", "alice@example.com")
	login := loginUser(t, svc, "alice")
	_, err := svc.Refresh(context.Background(), login.RefreshToken)
	require.NoError(t, err)

	_, err = svc.Refresh(context.Background(), login.RefreshToken)

	requireAppError(t, err, "AUTH_REFRESH_REUSED", 1006)
	require.Equal(t, 0, refreshes.ActiveCount(login.User.ID))
}

func TestRefreshRejectsExpiredToken(t *testing.T) {
	svc, _, refreshes, clock := newTestService(t)
	registerUser(t, svc, "alice", "alice@example.com")
	login := loginUser(t, svc, "alice")
	*clock = clock.Add(2 * time.Hour)

	_, err := svc.Refresh(context.Background(), login.RefreshToken)

	requireAppError(t, err, "AUTH_REFRESH_INVALID", 1005)
	require.Equal(t, 0, refreshes.ActiveCount(login.User.ID))
}

func TestRefreshRejectsDisabledUser(t *testing.T) {
	svc, users, refreshes, _ := newTestService(t)
	view := registerUser(t, svc, "alice", "alice@example.com")
	login := loginUser(t, svc, "alice")
	users.SetStatus(view.ID, usermodel.StatusDisabled)

	_, err := svc.Refresh(context.Background(), login.RefreshToken)

	requireAppError(t, err, "AUTH_ACCOUNT_DISABLED", 1007)
	require.Equal(t, 0, refreshes.ActiveCount(view.ID))
}

func TestRefreshRejectsUnknownToken(t *testing.T) {
	svc, _, _, _ := newTestService(t)

	_, err := svc.Refresh(context.Background(), "not-a-real-token")

	requireAppError(t, err, "AUTH_REFRESH_INVALID", 1005)
}

func TestLogoutIsIdempotent(t *testing.T) {
	svc, _, refreshes, _ := newTestService(t)
	registerUser(t, svc, "alice", "alice@example.com")
	login := loginUser(t, svc, "alice")

	require.NoError(t, svc.Logout(context.Background(), login.RefreshToken))
	require.NoError(t, svc.Logout(context.Background(), login.RefreshToken))

	require.Equal(t, 0, refreshes.ActiveCount(login.User.ID))
}

func TestLogoutWithoutTokenIsNoop(t *testing.T) {
	svc, _, _, _ := newTestService(t)

	require.NoError(t, svc.Logout(context.Background(), ""))
}
