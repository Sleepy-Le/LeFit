package middleware_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"lefit/backend/internal/auth/token"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/testsupport/authfake"
	userhandler "lefit/backend/internal/user/handler"
	usermodel "lefit/backend/internal/user/model"
)

const authTestSecret = "0123456789abcdef0123456789abcdef"

type authFixture struct {
	router *gin.Engine
	tokens *token.Manager
	users  *authfake.UserRepo
}

func newAuthFixture() *authFixture {
	gin.SetMode(gin.TestMode)
	users := authfake.NewUserRepo()
	tokens := token.NewManager(authTestSecret, 15*time.Minute)

	engine := gin.New()
	engine.Use(middleware.RequestID(), middleware.ErrorHandler(discardLogger()))

	protected := engine.Group("/api/v1")
	protected.Use(middleware.Auth(tokens, users))
	protected.GET("/users/me", userhandler.New().Me)

	admin := protected.Group("/admin")
	admin.Use(middleware.RequireRole("ADMIN"))
	admin.GET("/ping", func(c *gin.Context) {
		response.OK(c, gin.H{"pong": true})
	})

	return &authFixture{router: engine, tokens: tokens, users: users}
}

func seedAuthUser(t *testing.T, users *authfake.UserRepo, username, role string) *usermodel.User {
	t.Helper()
	user := &usermodel.User{
		Username:     username,
		Email:        username + "@example.com",
		PasswordHash: "not-used",
		Status:       usermodel.StatusActive,
	}
	require.NoError(t, users.CreateWithRole(context.Background(), user, role))
	return user
}

func issueToken(t *testing.T, manager *token.Manager, userID uint64, role string, now time.Time) string {
	t.Helper()
	raw, _, err := manager.Issue(userID, role, now)
	require.NoError(t, err)
	return raw
}

func authedRequest(engine *gin.Engine, path, rawToken string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if rawToken != "" {
		req.Header.Set("Authorization", "Bearer "+rawToken)
	}
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func decodeAuthBody(t *testing.T, rec *httptest.ResponseRecorder) envelope {
	t.Helper()
	var body envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body
}

func TestAuthRejectsMissingToken(t *testing.T) {
	fixture := newAuthFixture()

	rec := authedRequest(fixture.router, "/api/v1/users/me", "")

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	body := decodeAuthBody(t, rec)
	require.Equal(t, 1003, body.Code)
	require.Equal(t, "AUTH_TOKEN_INVALID", body.ErrorKey)
}

func TestAuthRejectsMalformedToken(t *testing.T) {
	fixture := newAuthFixture()

	rec := authedRequest(fixture.router, "/api/v1/users/me", "not-a-jwt")

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "AUTH_TOKEN_INVALID", decodeAuthBody(t, rec).ErrorKey)
}

func TestAuthRejectsExpiredToken(t *testing.T) {
	fixture := newAuthFixture()
	user := seedAuthUser(t, fixture.users, "alice", "USER")
	raw := issueToken(t, fixture.tokens, user.ID, "USER", time.Now().Add(-time.Hour))

	rec := authedRequest(fixture.router, "/api/v1/users/me", raw)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	body := decodeAuthBody(t, rec)
	require.Equal(t, 1004, body.Code)
	require.Equal(t, "AUTH_TOKEN_EXPIRED", body.ErrorKey)
}

func TestAuthRejectsUnknownUser(t *testing.T) {
	fixture := newAuthFixture()
	raw := issueToken(t, fixture.tokens, 999, "USER", time.Now())

	rec := authedRequest(fixture.router, "/api/v1/users/me", raw)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "AUTH_TOKEN_INVALID", decodeAuthBody(t, rec).ErrorKey)
}

func TestAuthRejectsDisabledUserOnEveryRequest(t *testing.T) {
	fixture := newAuthFixture()
	user := seedAuthUser(t, fixture.users, "alice", "USER")
	raw := issueToken(t, fixture.tokens, user.ID, "USER", time.Now())
	fixture.users.SetStatus(user.ID, usermodel.StatusDisabled)

	rec := authedRequest(fixture.router, "/api/v1/users/me", raw)

	require.Equal(t, http.StatusForbidden, rec.Code)
	body := decodeAuthBody(t, rec)
	require.Equal(t, 1007, body.Code)
	require.Equal(t, "AUTH_ACCOUNT_DISABLED", body.ErrorKey)
}

func TestUsersMeReturnsCurrentUser(t *testing.T) {
	fixture := newAuthFixture()
	user := seedAuthUser(t, fixture.users, "alice", "USER")
	raw := issueToken(t, fixture.tokens, user.ID, "USER", time.Now())

	rec := authedRequest(fixture.router, "/api/v1/users/me", raw)

	require.Equal(t, http.StatusOK, rec.Code)
	body := decodeAuthBody(t, rec)
	require.Equal(t, 0, body.Code)
	require.Equal(t, "alice", body.Data["username"])
	require.Equal(t, "alice@example.com", body.Data["email"])
	require.Equal(t, "USER", body.Data["role"])
	require.Equal(t, float64(usermodel.StatusActive), body.Data["status"])
}

func TestUserCannotAccessAdminEndpoint(t *testing.T) {
	fixture := newAuthFixture()
	user := seedAuthUser(t, fixture.users, "alice", "USER")
	raw := issueToken(t, fixture.tokens, user.ID, "USER", time.Now())

	rec := authedRequest(fixture.router, "/api/v1/admin/ping", raw)

	require.Equal(t, http.StatusForbidden, rec.Code)
	body := decodeAuthBody(t, rec)
	require.Equal(t, 1008, body.Code)
	require.Equal(t, "AUTH_FORBIDDEN", body.ErrorKey)
}

func TestAdminCanAccessAdminEndpoint(t *testing.T) {
	fixture := newAuthFixture()
	admin := seedAuthUser(t, fixture.users, "admin", "ADMIN")
	raw := issueToken(t, fixture.tokens, admin.ID, "ADMIN", time.Now())

	rec := authedRequest(fixture.router, "/api/v1/admin/ping", raw)

	require.Equal(t, http.StatusOK, rec.Code)
	body := decodeAuthBody(t, rec)
	require.Equal(t, true, body.Data["pong"])
}

func TestAdminEndpointRequiresAuthentication(t *testing.T) {
	fixture := newAuthFixture()

	rec := authedRequest(fixture.router, "/api/v1/admin/ping", "")

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "AUTH_TOKEN_INVALID", decodeAuthBody(t, rec).ErrorKey)
}
