package middleware

import (
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
)

func AccessLog(log *slog.Logger, slowThreshold ...time.Duration) gin.HandlerFunc {
	threshold := 3 * time.Second
	if len(slowThreshold) > 0 && slowThreshold[0] > 0 {
		threshold = slowThreshold[0]
	}
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		status := c.Writer.Status()
		latency := time.Since(start)
		errorCode := 0
		errorKey := ""
		if value, ok := c.Get(ContextErrorKey); ok {
			if appErr, ok := value.(*apperr.Error); ok {
				errorCode = appErr.Code
				errorKey = appErr.Key
			}
		}
		method := c.Request.Method
		switch method {
		case "GET", "HEAD", "OPTIONS", "POST", "PUT", "PATCH", "DELETE":
		default:
			method = "OTHER"
		}
		attrs := []any{
			"purpose", purpose(c, status),
			"request_id", response.RequestID(c),
			"method", method,
			"path", c.FullPath(),
			"status", status,
			"latency_ms", latency.Milliseconds(),
			"error_code", errorCode,
			"error_key", errorKey,
		}

		switch {
		case status >= 500:
			log.Error("http_request", attrs...)
		case status >= 400:
			log.Warn("http_request", attrs...)
		default:
			log.Info("http_request", attrs...)
		}
		if latency >= threshold {
			log.Warn(
				"slow_request",
				"request_id", response.RequestID(c),
				"method", method,
				"path", c.FullPath(),
				"status", status,
				"latency_ms", latency.Milliseconds(),
				"threshold_ms", threshold.Milliseconds(),
				"error_code", errorCode,
				"error_key", errorKey,
			)
		}
	}
}

func purpose(c *gin.Context, status int) string {
	path := c.FullPath()
	switch {
	case strings.HasPrefix(path, "/api/v1/admin/users/"):
		return "permission"
	case strings.HasPrefix(path, "/api/v1/admin/"):
		return "admin"
	case strings.HasPrefix(path, "/api/v1/privacy") || strings.HasSuffix(path, "/confirmations"):
		return "consent"
	case path == "/api/v1/rights/download" || path == "/api/v1/rights/export":
		return "export"
	case path == "/api/v1/rights/actions":
		switch c.GetString("rights_operation") {
		case "export":
			return "export"
		case "close":
			return "closure"
		}
		return "rights"
	case strings.HasPrefix(path, "/api/v1/auth/") || status >= 400:
		return "security"
	default:
		return "network"
	}
}
