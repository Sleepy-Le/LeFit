package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"lefit/backend/internal/auth"
	"lefit/backend/internal/auth/handler"
	"lefit/backend/internal/auth/service"
	"lefit/backend/internal/auth/token"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/platform/ratelimit"
	"lefit/backend/internal/terms"
	"lefit/backend/internal/testsupport/authfake"
	usermodel "lefit/backend/internal/user/model"
)

const handlerTestSecret = "0123456789abcdef0123456789abcdef"

func newTestAPI(t *testing.T) (*gin.Engine, *authfake.UserRepo, *authfake.RefreshRepo) {
	t.Helper()
	return newTestAPIWithLimits(t, auth.RouteLimits{})
}

func newTestAPIWithLimits(
	t *testing.T,
	limits auth.RouteLimits,
	sameSite ...http.SameSite,
) (*gin.Engine, *authfake.UserRepo, *authfake.RefreshRepo) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	users := authfake.NewUserRepo()
	refreshes := authfake.NewRefreshRepo()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(
		users,
		refreshes,
		token.NewManager(handlerTestSecret, 15*time.Minute),
		time.Hour,
		bcrypt.MinCost,
		log,
	)
	h := handler.New(svc, time.Hour, false, "", sameSite...)

	engine := gin.New()
	engine.Use(middleware.RequestID(), middleware.ErrorHandler(log))
	auth.RegisterRoutes(engine, h, limits)
	return engine, users, refreshes
}

func seedUser(t *testing.T, users *authfake.UserRepo, username, email, plain string) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.MinCost)
	require.NoError(t, err)
	user := &usermodel.User{
		Username:     username,
		Email:        email,
		PasswordHash: string(hash),
		Status:       usermodel.StatusActive,
	}
	require.NoError(t, users.CreateWithRole(context.Background(), user, "USER"))
}

func postJSON(t *testing.T, engine *gin.Engine, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body
}

func TestRegisterIgnoresClientSuppliedRole(t *testing.T) {
	engine, users, _ := newTestAPI(t)

	rec := postJSON(t, engine, "/api/v1/auth/register", map[string]any{
		"confirmations": terms.Current(),
		"username":      "carol",
		"email":         "carol@example.com",
		"password":      "password123",
		"role":          "ADMIN",
	})

	require.Equal(t, http.StatusOK, rec.Code)
	body := decodeBody(t, rec)
	require.Equal(t, float64(0), body["code"])
	data := body["data"].(map[string]any)
	user := data["user"].(map[string]any)
	require.Equal(t, "USER", user["role"])

	stored, err := users.FindByUsername(context.Background(), "carol")
	require.NoError(t, err)
	require.Len(t, stored.Roles, 1)
	require.Equal(t, "USER", stored.Roles[0].Code)
}

func TestRegisterReturnsChineseFieldErrors(t *testing.T) {
	engine, _, _ := newTestAPI(t)

	rec := postJSON(t, engine, "/api/v1/auth/register", map[string]any{
		"username": "ab",
	})

	require.Equal(t, http.StatusBadRequest, rec.Code)
	body := decodeBody(t, rec)
	require.Equal(t, float64(1001), body["code"])
	require.Equal(t, "AUTH_INVALID_INPUT", body["error_key"])
	data := body["data"].(map[string]any)
	fields := data["fields"].([]any)
	require.NotEmpty(t, fields)

	foundRequiredMessage := false
	for _, raw := range fields {
		field := raw.(map[string]any)
		if message, ok := field["message"].(string); ok && bytes.Contains([]byte(message), []byte("必填")) {
			foundRequiredMessage = true
		}
	}
	require.True(t, foundRequiredMessage, "expected localized required message")
}

func TestLoginSetsHardenedRefreshCookie(t *testing.T) {
	engine, users, _ := newTestAPI(t)
	seedUser(t, users, "alice", "alice@example.com", "password123")

	rec := postJSON(t, engine, "/api/v1/auth/login", map[string]any{
		"usernameOrEmail": "alice",
		"password":        "password123",
	})

	require.Equal(t, http.StatusOK, rec.Code)
	body := decodeBody(t, rec)
	data := body["data"].(map[string]any)
	require.NotEmpty(t, data["access_token"])
	require.Equal(t, float64(900), data["expires_in"])

	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	cookie := cookies[0]
	require.Equal(t, handler.RefreshCookieName, cookie.Name)
	require.NotEmpty(t, cookie.Value)
	require.True(t, cookie.HttpOnly)
	require.Equal(t, "/api/v1/auth", cookie.Path)
	require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
}

func TestLoginRateLimitReturnsRetryAfter(t *testing.T) {
	engine, _, _ := newTestAPIWithLimits(t, auth.RouteLimits{
		Login: middleware.RateLimit(denyLimiter{}, middleware.RateLimitOptions{
			Scope:   "auth:login",
			Limit:   5,
			Window:  5 * time.Minute,
			KeyFunc: middleware.RateLimitInternalKey,
			Error:   apperr.ErrLoginRateLimited,
		}),
	})

	rec := postJSON(t, engine, "/api/v1/auth/login", map[string]any{
		"usernameOrEmail": "alice",
		"password":        "password123",
	})

	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.Equal(t, "60", rec.Header().Get("Retry-After"))
	body := decodeBody(t, rec)
	require.Equal(t, "AUTH_LOGIN_RATE_LIMITED", body["error_key"])
}

type denyLimiter struct{}

func (denyLimiter) Allow(
	context.Context,
	string,
	int,
	time.Duration,
	time.Duration,
) (ratelimit.Result, error) {
	return ratelimit.Result{Allowed: false, RetryAfter: time.Minute}, nil
}

func TestLoginSetsConfiguredSameSiteAndNoStore(t *testing.T) {
	engine, users, _ := newTestAPIWithLimits(
		t,
		auth.RouteLimits{},
		http.SameSiteStrictMode,
	)
	seedUser(t, users, "alice", "alice@example.com", "password123")

	rec := postJSON(t, engine, "/api/v1/auth/login", map[string]any{
		"usernameOrEmail": "alice",
		"password":        "password123",
	})

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	require.Equal(t, http.SameSiteStrictMode, rec.Result().Cookies()[0].SameSite)
}

func TestRefreshWithCookieRotates(t *testing.T) {
	engine, users, _ := newTestAPI(t)
	seedUser(t, users, "alice", "alice@example.com", "password123")

	loginRec := postJSON(t, engine, "/api/v1/auth/login", map[string]any{
		"usernameOrEmail": "alice",
		"password":        "password123",
	})
	original := loginRec.Result().Cookies()[0]

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", nil)
	req.AddCookie(original)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	require.NotEqual(t, original.Value, cookies[0].Value)
}

func TestRefreshWithoutCookieReturnsAuthError(t *testing.T) {
	engine, _, _ := newTestAPI(t)

	rec := postJSON(t, engine, "/api/v1/auth/refresh", map[string]any{})

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	body := decodeBody(t, rec)
	require.Equal(t, float64(1005), body["code"])
	require.Equal(t, "AUTH_REFRESH_INVALID", body["error_key"])
}

func TestLogoutWithoutCookieIsIdempotent(t *testing.T) {
	engine, _, _ := newTestAPI(t)

	rec := postJSON(t, engine, "/api/v1/auth/logout", map[string]any{})

	require.Equal(t, http.StatusOK, rec.Code)
	body := decodeBody(t, rec)
	require.Equal(t, float64(0), body["code"])
	require.Equal(t, "", body["error_key"])
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	require.Equal(t, -1, cookies[0].MaxAge)
}

func TestLoginFailureUsesUnifiedEnvelope(t *testing.T) {
	engine, users, _ := newTestAPI(t)
	seedUser(t, users, "alice", "alice@example.com", "password123")

	rec := postJSON(t, engine, "/api/v1/auth/login", map[string]any{
		"usernameOrEmail": "alice",
		"password":        "wrong-password",
	})

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	body := decodeBody(t, rec)
	require.Equal(t, float64(1002), body["code"])
	require.Equal(t, "AUTH_INVALID_CREDENTIALS", body["error_key"])
	require.NotEmpty(t, body["message"])
	require.NotEmpty(t, body["request_id"])
	for _, key := range []string{"code", "error_key", "message", "data", "request_id"} {
		require.Contains(t, body, key)
	}
}
