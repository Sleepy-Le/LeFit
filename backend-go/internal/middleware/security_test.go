package middleware_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"lefit/backend/internal/middleware"
)

func newSecurityRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := gin.New()
	engine.Use(
		middleware.RequestID(),
		middleware.ErrorHandler(log),
		middleware.SecurityHeaders(),
		middleware.CSRFProtection([]string{"http://localhost:5173"}),
	)
	engine.POST("/action", func(c *gin.Context) { c.Status(http.StatusOK) })
	engine.GET("/action", func(c *gin.Context) { c.Status(http.StatusOK) })
	return engine
}

func TestSecurityHeaders(t *testing.T) {
	engine := newSecurityRouter()
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/action", nil))

	require.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	require.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	require.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	require.NotEmpty(t, rec.Header().Get("Permissions-Policy"))
	require.NotEmpty(t, rec.Header().Get("Content-Security-Policy"))
	require.Empty(t, rec.Header().Get("Strict-Transport-Security"))
}

func TestSecurityHeadersRejectsSpoofedScheme(t *testing.T) {
	engine := newSecurityRouter()
	request := httptest.NewRequest(http.MethodGet, "/action", nil)
	request.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, request)

	require.Empty(t, rec.Header().Get("Strict-Transport-Security"))
	request = httptest.NewRequest(http.MethodGet, "https://localhost/action", nil)
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, request)
	require.Contains(t, rec.Header().Get("Strict-Transport-Security"), "max-age=31536000")
}

func TestCSRFProtection(t *testing.T) {
	engine := newSecurityRouter()

	tests := []struct {
		name       string
		origin     string
		referer    string
		host       string
		wantStatus int
	}{
		{name: "no browser origin", wantStatus: http.StatusOK},
		{name: "allowed origin", origin: "http://localhost:5173", wantStatus: http.StatusOK},
		{name: "same host origin", origin: "https://api.example.com", host: "api.example.com", wantStatus: http.StatusForbidden},
		{name: "rejected origin", origin: "https://evil.example", host: "api.example.com", wantStatus: http.StatusForbidden},
		{name: "allowed referer", referer: "http://localhost:5173/chat", wantStatus: http.StatusOK},
		{name: "rejected referer", referer: "https://evil.example/chat", host: "api.example.com", wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/action", nil)
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			if test.referer != "" {
				request.Header.Set("Referer", test.referer)
			}
			if test.host != "" {
				request.Host = test.host
			}
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, request)
			require.Equal(t, test.wantStatus, rec.Code)
			if test.wantStatus == http.StatusForbidden {
				require.Contains(t, rec.Body.String(), "AUTH_ORIGIN_REJECTED")
			}
		})
	}
}

func TestCSRFProtectionAllowsSafeMethods(t *testing.T) {
	engine := newSecurityRouter()
	request := httptest.NewRequest(http.MethodGet, "/action", nil)
	request.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, request)

	require.Equal(t, http.StatusOK, rec.Code)
}
