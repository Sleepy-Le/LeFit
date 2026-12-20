package middleware

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
)

func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.Writer.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")
		header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		// The TLS-terminating gateway sets its own HSTS header.
		if c.Request.TLS != nil {
			header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}

func CSRFProtection(allowedOrigins []string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		if origin = strings.TrimSpace(origin); origin != "" {
			allowed[origin] = struct{}{}
		}
	}
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
			c.Next()
			return
		}

		if c.Request.URL.Path == "/api/v1/auth/refresh" || c.Request.URL.Path == "/api/v1/auth/logout" {
			if strings.TrimSpace(c.GetHeader("Origin")) == "" && strings.TrimSpace(c.GetHeader("Referer")) == "" {
				c.Error(apperr.ErrOriginRejected)
				c.Abort()
				return
			}
		}
		if origin := strings.TrimSpace(c.GetHeader("Origin")); origin != "" {
			if !originAllowed(origin, allowed) {
				c.Error(apperr.ErrOriginRejected)
				c.Abort()
				return
			}
			c.Next()
			return
		}
		if referer := strings.TrimSpace(c.GetHeader("Referer")); referer != "" {
			if !refererAllowed(referer, allowed) {
				c.Error(apperr.ErrOriginRejected)
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

func originAllowed(origin string, allowed map[string]struct{}) bool {
	_, ok := allowed[origin]
	return ok
}

func refererAllowed(referer string, allowed map[string]struct{}) bool {
	parsed, err := url.Parse(referer)
	return err == nil && parsed.User == nil && originAllowed(parsed.Scheme+"://"+parsed.Host, allowed)
}
