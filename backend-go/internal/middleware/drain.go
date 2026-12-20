package middleware

import (
	"time"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/platform/lifecycle"
)

func RejectWhenDraining(state *lifecycle.DrainState) gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.URL.Path {
		case "/healthz", "/readyz":
			c.Next()
			return
		}
		if state.Draining() {
			c.Error(apperr.ErrShuttingDown.WithRetryAfter(5 * time.Second))
			c.Abort()
			return
		}
		c.Next()
	}
}
