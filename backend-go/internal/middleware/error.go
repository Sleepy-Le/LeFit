package middleware

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
)

const ContextErrorKey = "app_error"

func ErrorHandler(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 {
			return
		}

		err := c.Errors.Last().Err
		var appErr *apperr.Error
		if !errors.As(err, &appErr) {
			log.Error(
				"unhandled request error",
				"request_id", response.RequestID(c),
				"error_class", apperr.LogValue(err),
			)
			appErr = apperr.ErrInternal.WithCause(err)
		} else if appErr.HTTPStatus >= http.StatusInternalServerError {
			log.Error(
				"request failed",
				"request_id", response.RequestID(c),
				"error_key", appErr.Key,
				"purpose", "security",
			)
		}
		c.Set(ContextErrorKey, appErr)

		if c.Writer.Written() {
			return
		}
		response.Fail(c, appErr)
	}
}
