package middleware

import (
	"context"
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/auth/token"
	"lefit/backend/internal/common/apperr"
	usermodel "lefit/backend/internal/user/model"
	userrepo "lefit/backend/internal/user/repository"
)

const (
	ContextUserIDKey   = "user_id"
	ContextUserRoleKey = "user_role"
	ContextUserKey     = "auth_user"
)

type UserReader interface {
	FindByID(ctx context.Context, id uint64) (*usermodel.User, error)
}

func Auth(tokens *token.Manager, users UserReader) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			c.Error(apperr.ErrTokenInvalid)
			c.Abort()
			return
		}
		raw := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		claims, err := tokens.Parse(raw)
		if errors.Is(err, token.ErrTokenExpired) {
			c.Error(apperr.ErrTokenExpired)
			c.Abort()
			return
		}
		if err != nil {
			c.Error(apperr.ErrTokenInvalid)
			c.Abort()
			return
		}

		user, err := users.FindByID(c.Request.Context(), claims.UserID)
		if errors.Is(err, userrepo.ErrNotFound) {
			c.Error(apperr.ErrTokenInvalid)
			c.Abort()
			return
		}
		if err != nil {
			c.Error(apperr.ErrInternal.WithCause(err))
			c.Abort()
			return
		}
		if user.Status != usermodel.StatusActive {
			c.Error(apperr.ErrAccountDisabled)
			c.Abort()
			return
		}

		c.Set(ContextUserIDKey, user.ID)
		c.Set(ContextUserRoleKey, user.RoleCode())
		c.Set(ContextUserKey, user)
		c.Next()
	}
}

func RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		actual, ok := c.Get(ContextUserRoleKey)
		current, _ := actual.(string)
		if !ok || current != role {
			c.Error(apperr.ErrForbidden)
			c.Abort()
			return
		}
		c.Next()
	}
}
