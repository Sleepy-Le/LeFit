package middleware

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/platform/ratelimit"
	redisclient "lefit/backend/internal/platform/redis"
)

type fakeRateLimiter struct {
	result ratelimit.Result
	err    error
	key    string
}

func (f *fakeRateLimiter) Allow(
	_ context.Context,
	key string,
	_ int,
	_, _ time.Duration,
) (ratelimit.Result, error) {
	f.key = key
	return f.result, f.err
}

func newRateLimitEngine(limiter RateLimiter, seedUser bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := gin.New()
	engine.Use(RequestID(), ErrorHandler(log))
	handlers := make([]gin.HandlerFunc, 0, 4)
	if seedUser {
		handlers = append(handlers, func(c *gin.Context) {
			c.Set(ContextUserIDKey, uint64(7))
		})
	}
	handlers = append(handlers,
		RateLimit(limiter, RateLimitOptions{
			Scope:   "test",
			Limit:   1,
			Window:  time.Minute,
			KeyFunc: RateLimitUserKey,
			Error:   apperr.ErrChatRateLimited,
			Log:     log,
		}),
		func(c *gin.Context) {
			c.Status(http.StatusOK)
		},
	)
	engine.GET("/limited", handlers...)
	return engine
}

func TestRateLimitAllowsRequest(t *testing.T) {
	limiter := &fakeRateLimiter{result: ratelimit.Result{Allowed: true}}
	engine := newRateLimitEngine(limiter, true)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/limited", nil)
	engine.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "test:user:7", limiter.key)
}

func TestRateLimitRejectsWithRetryAfter(t *testing.T) {
	limiter := &fakeRateLimiter{result: ratelimit.Result{
		Allowed:    false,
		RetryAfter: 42 * time.Second,
	}}
	engine := newRateLimitEngine(limiter, true)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/limited", nil)
	engine.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusTooManyRequests, recorder.Code)
	require.Equal(t, "42", recorder.Header().Get("Retry-After"))
	require.Contains(t, recorder.Body.String(), "CHAT_RATE_LIMITED")
}

func TestRateLimitFailsClosedWhenRedisFails(t *testing.T) {
	limiter := &fakeRateLimiter{err: errors.New("redis unavailable")}
	engine := newRateLimitEngine(limiter, true)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/limited", nil)
	engine.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusServiceUnavailable, recorder.Code)
	require.Contains(t, recorder.Body.String(), "SYSTEM_NOT_READY")
}

func TestRateLimitRequiresKey(t *testing.T) {
	limiter := &fakeRateLimiter{result: ratelimit.Result{Allowed: true}}
	engine := newRateLimitEngine(limiter, false)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/limited", nil)
	engine.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusForbidden, recorder.Code)
	require.Empty(t, limiter.key)
}

func TestRateLimitUserSessionKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	context, _ := gin.CreateTestContext(httptest.NewRecorder())
	context.Set(ContextUserIDKey, uint64(7))
	context.Params = gin.Params{{Key: "id", Value: "12"}}

	key, ok := RateLimitUserSessionKey(context)
	require.True(t, ok)
	require.Equal(t, "user:7:session:12", key)
}

func TestRateLimitWithRealRedis(t *testing.T) {
	url := os.Getenv("LEFIT_REDIS_URL")
	if url == "" {
		t.Skip("LEFIT_REDIS_URL is not set")
	}
	client, err := redisclient.New(context.Background(), redisclient.Options{URL: url})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	t.Cleanup(func() {
		client.Del(context.Background(), "lefit:rl:test-redis:user:99999:window")
	})

	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := gin.New()
	engine.Use(RequestID(), ErrorHandler(log))
	engine.GET("/redis-limited", func(c *gin.Context) {
		c.Set(ContextUserIDKey, uint64(99999))
	}, RateLimit(ratelimit.New(client), RateLimitOptions{
		Scope:   "test-redis",
		Limit:   1,
		Window:  time.Minute,
		KeyFunc: RateLimitUserKey,
		Error:   apperr.ErrChatRateLimited,
		Log:     log,
	}), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	first := httptest.NewRecorder()
	engine.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/redis-limited", nil))
	require.Equal(t, http.StatusOK, first.Code)

	second := httptest.NewRecorder()
	engine.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/redis-limited", nil))
	require.Equal(t, http.StatusTooManyRequests, second.Code)
	require.NotEmpty(t, second.Header().Get("Retry-After"))
	require.Contains(t, second.Body.String(), "CHAT_RATE_LIMITED")
}
