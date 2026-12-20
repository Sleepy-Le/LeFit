package middleware

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/platform/ratelimit"
)

type RateLimiter interface {
	Allow(
		ctx context.Context,
		key string,
		limit int,
		window, lock time.Duration,
	) (ratelimit.Result, error)
}

type RateLimitOptions struct {
	Scope   string
	Limit   int
	Window  time.Duration
	Lock    time.Duration
	KeyFunc func(*gin.Context) (string, bool)
	Error   *apperr.Error
	Log     *slog.Logger
}

func RateLimit(limiter RateLimiter, options RateLimitOptions) gin.HandlerFunc {
	if options.Log == nil {
		options.Log = slog.Default()
	}
	if options.KeyFunc == nil {
		options.KeyFunc = RateLimitInternalKey
	}
	if options.Error == nil {
		options.Error = apperr.ErrInternal
	}
	return func(c *gin.Context) {
		key, ok := options.KeyFunc(c)
		if !ok || key == "" {
			c.Error(apperr.ErrForbidden)
			c.Abort()
			return
		}
		result, err := limiter.Allow(
			c.Request.Context(),
			options.Scope+":"+key,
			options.Limit,
			options.Window,
			options.Lock,
		)
		if err != nil {
			options.Log.Warn("rate limit check failed", "scope", options.Scope, "error", apperr.LogValue(err))
			c.Error(apperr.ErrNotReady.WithCause(err))
			c.Abort()
			return
		}
		if !result.Allowed {
			c.Error(options.Error.WithRetryAfter(result.RetryAfter))
			c.Abort()
			return
		}
		c.Next()
	}
}

func RateLimitUserKey(c *gin.Context) (string, bool) {
	value, exists := c.Get(ContextUserIDKey)
	if !exists {
		return "", false
	}
	userID, ok := value.(uint64)
	if !ok || userID == 0 {
		return "", false
	}
	return "user:" + strconv.FormatUint(userID, 10), true
}

func RateLimitUserSessionKey(c *gin.Context) (string, bool) {
	base, ok := RateLimitUserKey(c)
	if !ok {
		return "", false
	}
	sessionID := c.Param("id")
	if sessionID == "" {
		return "", false
	}
	return base + ":session:" + sessionID, true
}

func RateLimitInternalKey(c *gin.Context) (string, bool) {
	return "internal:shared", true
}

// ResourceLimits uses Gin route templates, never untrusted raw paths as keys.
func ResourceLimits(l *ratelimit.Limiter, routes map[string]ratelimit.Resource) gin.HandlerFunc {
	return func(c *gin.Context) {
		r, ok := routes[c.Request.Method+" "+c.FullPath()]
		if !ok {
			c.Next()
			return
		}
		uid := c.GetUint64(ContextUserIDKey)
		if uid == 0 {
			c.Abort()
			c.Error(apperr.ErrForbidden)
			return
		}
		ctx := c.Request.Context()
		a, err := r.Take(ctx, l, uid)
		if err != nil {
			c.Abort()
			c.Error(apperr.ErrNotReady)
			return
		}
		if a.Blocked != "" {
			c.Abort()
			limited := apperr.ErrResourceLimit
			if r.Scope == "chat" {
				limited = apperr.ErrChatRateLimited
			}
			c.Error(limited.WithRetryAfter(a.RetryAfter))
			return
		}
		defer a.Release()
		if r.Timeout > 0 {
			deadline, cancel := context.WithTimeout(ctx, r.Timeout)
			defer cancel()
			c.Request = c.Request.WithContext(deadline)
		}
		c.Next()
	}
}
