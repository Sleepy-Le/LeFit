package main

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/platform/config"
	"lefit/backend/internal/platform/ratelimit"
	redisclient "lefit/backend/internal/platform/redis"
)

func TestResourceBudgets(t *testing.T) {
	url := os.Getenv("LEFIT_REDIS_URL")
	if url == "" {
		t.Skip("isolated Redis required")
	}
	client, err := redisclient.New(context.Background(), redisclient.Options{URL: url})
	require.NoError(t, err)
	defer client.Close()
	routes := resourceLimits(&config.Config{RateLimit: config.RateLimitConfig{ChatPerMinute: 1, ChatGlobalPerMinute: 2, VisionPerMinute: 1, PolishPerMinute: 1, GlobalMultiplier: 2}})
	for _, path := range []string{"/api/v1/food/recognitions", "/api/v1/food/journal/:date/polish", "/api/v1/chat/sessions/:id/messages"} {
		policy, ok := routes["POST "+path]
		require.True(t, ok)
		policy.Scope += ":" + uuid.NewString()
		policies := map[string]ratelimit.Resource{"POST " + path: policy}
		r := gin.New()
		var uid uint64
		calls := 0
		r.Use(middleware.RequestID(), middleware.ErrorHandler(slog.New(slog.NewTextHandler(io.Discard, nil))), func(c *gin.Context) { c.Set(middleware.ContextUserIDKey, uid) }, middleware.ResourceLimits(ratelimit.New(client), policies))
		r.POST(path, func(c *gin.Context) { calls++; c.Data(200, "text/event-stream", []byte("event: done\n\n")) })
		request := func(id uint64, want int) {
			uid = id
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest("POST", path, nil))
			require.Equal(t, want, rec.Code)
			if want != 200 {
				require.NotContains(t, rec.Body.String(), "event:")
				require.Contains(t, rec.Header().Get("Content-Type"), "application/json")
			}
			if want == 429 {
				require.NotEmpty(t, rec.Header().Get("Retry-After"))
			}
		}
		request(1, 200)
		request(1, 429)
		request(2, 200)
		request(3, 429)
		require.Equal(t, 2, calls)
	}
	// An expired or cancelled request must not hold its lease until TTL.
	policy := ratelimit.Resource{Scope: uuid.NewString(), Window: time.Minute, User: 4, Global: 4, ActiveGlobal: 1, ActiveUser: 1, Timeout: 25 * time.Millisecond}
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.ErrorHandler(slog.Default()), func(c *gin.Context) { c.Set(middleware.ContextUserIDKey, uint64(7)) }, middleware.ResourceLimits(ratelimit.New(client), map[string]ratelimit.Resource{"POST /slow": policy}))
	calls := 0
	r.POST("/slow", func(c *gin.Context) { calls++; <-c.Request.Context().Done(); c.Status(504) })
	for _, want := range []int{504, 504, 503} {
		if want == 503 {
			require.NoError(t, client.Close())
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("POST", "/slow", nil))
		require.Equal(t, want, rec.Code)
	}
	require.Equal(t, 2, calls)
}
