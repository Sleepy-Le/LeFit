package handler

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"lefit/backend/internal/auth/dto"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/validate"
	"lefit/backend/internal/platform/config"
	"lefit/backend/internal/platform/ratelimit"
)

type Budgets interface {
	Acquire(context.Context, ...ratelimit.Bucket) (ratelimit.Admission, error)
	Allow(context.Context, string, int, time.Duration, time.Duration) (ratelimit.Result, error)
}
type protection struct {
	limits Budgets
	cfg    config.RateLimitConfig
	secret string
}

func (h *Handler) WithProtection(l Budgets, cfg config.RateLimitConfig, secret string) *Handler {
	h.guard = &protection{l, cfg, secret}
	return h
}

// Domain separation keeps admission keys distinct from authentication tokens.
func (p *protection) digest(c *gin.Context, identifier string) string {
	ip, err := netip.ParseAddr(c.ClientIP())
	if err != nil {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(p.secret))
	mac.Write([]byte("lefit:auth:v1\x00" + ip.Unmap().String() + "\x00" + strings.ToLower(strings.TrimSpace(identifier))))
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

// Source and global windows also bound the number of login pairs that can be created.
func (h *Handler) Source(scope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p := h.guard
		r := p.cfg
		count, window, global, limited := r.LoginIPAttempts, r.LoginWindow, r.LoginGlobalPerMinute, apperr.ErrLoginRateLimited
		switch scope {
		case "register":
			count, window, global, limited = r.RegisterAttempts, r.RegisterWindow, r.RegisterGlobalPerMinute, apperr.ErrRegisterRateLimited
		case "refresh":
			count, window, global, limited = 60, time.Minute, 300, apperr.ErrResourceLimit
		}
		id := p.digest(c, "")
		if id == "" {
			c.Abort()
			c.Error(apperr.ErrForbidden)
			return
		}
		a, err := p.limits.Acquire(c.Request.Context(),
			ratelimit.Bucket{Key: scope + ":" + id, Limit: count, TTL: window},
			ratelimit.Bucket{Key: scope + ":global", Limit: global, TTL: time.Minute})
		if err != nil {
			c.Abort()
			c.Error(apperr.ErrNotReady)
			return
		}
		if a.Blocked != "" {
			c.Abort()
			c.Error(limited.WithRetryAfter(a.RetryAfter))
			return
		}
		c.Next()
	}
}

func (h *Handler) admit(c *gin.Context, identifier string) func() {
	p := h.guard
	if p == nil {
		return func() {}
	}
	ctx := c.Request.Context()
	r := p.cfg
	if identifier != "" {
		result, err := p.limits.Allow(ctx, "login:pair:"+p.digest(c, identifier), r.LoginAttempts, r.LoginWindow, r.LoginLock)
		if err != nil {
			c.Error(apperr.ErrNotReady)
			return nil
		}
		if !result.Allowed {
			c.Error(apperr.ErrLoginRateLimited.WithRetryAfter(result.RetryAfter))
			return nil
		}
	}
	a, err := p.limits.Acquire(ctx,
		ratelimit.Bucket{Key: "hash:minute", Limit: r.HashPerMinute, TTL: time.Minute},
		ratelimit.Bucket{Key: "hash:active", Limit: r.HashConcurrency, TTL: time.Minute, Lease: true})
	if err != nil {
		c.Error(apperr.ErrNotReady)
		return nil
	}
	if a.Blocked != "" {
		c.Error(apperr.ErrResourceLimit.WithRetryAfter(a.RetryAfter))
		return nil
	}
	return a.Release
}

func bindAuth(c *gin.Context, dst any) bool {
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		c.Error(apperr.ErrAuthBodyLarge)
		return false
	}
	if err != nil || !utf8.Valid(raw) || json.Unmarshal(raw, dst) != nil {
		c.Error(apperr.ErrInvalidInput)
		return false
	}
	var password string
	switch req := dst.(type) {
	case *dto.RegisterRequest:
		req.Username = strings.TrimSpace(req.Username)
		req.Email = strings.ToLower(strings.TrimSpace(req.Email))
		password = req.Password
	case *dto.LoginRequest:
		req.UsernameOrEmail = strings.TrimSpace(req.UsernameOrEmail)
		password = req.Password
	}
	if err = binding.Validator.ValidateStruct(dst); err != nil {
		c.Error(validate.InvalidInput(err))
		return false
	}
	if len(password) > 72 {
		c.Error(apperr.ErrInvalidInput.WithFields([]apperr.FieldError{{Field: "password", Message: "密码不能超过 72 个 UTF-8 字节"}}))
		return false
	}
	return true
}
