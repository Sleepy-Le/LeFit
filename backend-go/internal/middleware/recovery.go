package middleware

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
)

func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Error("panic recovered",
					"request_id", response.RequestID(c),
					"purpose", "security",
				)
				if c.Writer.Written() {
					c.Abort()
					return
				}
				response.Fail(c, apperr.ErrInternal)
			}
		}()
		c.Next()
	}
}
