package middleware_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/middleware"
)

type envelope struct {
	Code      int            `json:"code"`
	ErrorKey  string         `json:"error_key"`
	Message   string         `json:"message"`
	Data      map[string]any `json:"data"`
	RequestID string         `json:"request_id"`
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestRouter(log *slog.Logger) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(
		middleware.RequestID(),
		middleware.AccessLog(log),
		middleware.Recovery(log),
		middleware.ErrorHandler(log),
		middleware.CORS([]string{"http://localhost:5173"}),
	)
	return r
}

func TestRequestIDGenerated(t *testing.T) {
	r := newTestRouter(discardLogger())
	r.GET("/ping", func(c *gin.Context) {
		response.OK(c, gin.H{"status": "ok"})
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	headerID := rec.Header().Get(middleware.HeaderRequestID)
	require.NotEmpty(t, headerID)

	var body envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, headerID, body.RequestID)
}

func TestRequestIDPreservesInboundValue(t *testing.T) {
	r := newTestRouter(discardLogger())
	r.GET("/ping", func(c *gin.Context) {
		response.OK(c, nil)
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(middleware.HeaderRequestID, "edge-abc12345")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, "edge-abc12345", rec.Header().Get(middleware.HeaderRequestID))
}

func TestRequestIDRejectsMalformedInboundValue(t *testing.T) {
	r := newTestRouter(discardLogger())
	r.GET("/ping", func(c *gin.Context) {
		response.OK(c, nil)
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(middleware.HeaderRequestID, "bad id with spaces")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	got := rec.Header().Get(middleware.HeaderRequestID)
	require.NotEqual(t, "bad id with spaces", got)
	require.Len(t, got, 36)
}

func TestErrorHandlerWritesUnifiedEnvelope(t *testing.T) {
	r := newTestRouter(discardLogger())
	r.GET("/fail", func(c *gin.Context) {
		time.Sleep(time.Millisecond)
		c.Error(apperr.ErrInvalidCredentials)
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fail", nil))

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	var body envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, 1002, body.Code)
	require.Equal(t, "AUTH_INVALID_CREDENTIALS", body.ErrorKey)
	require.NotEmpty(t, body.Message)
	require.NotEmpty(t, body.RequestID)
}

func TestErrorHandlerHidesUnknownErrors(t *testing.T) {
	r := newTestRouter(discardLogger())
	r.GET("/fail", func(c *gin.Context) {
		c.Error(errors.New("dial tcp 10.0.0.1:3306 secret"))
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fail", nil))

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	var body envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, 4001, body.Code)
	require.Equal(t, "SYSTEM_INTERNAL", body.ErrorKey)
	require.NotContains(t, rec.Body.String(), "dial tcp")
	require.NotContains(t, rec.Body.String(), "secret")
}

func TestRecoveryConvertsPanic(t *testing.T) {
	r := newTestRouter(discardLogger())
	r.GET("/panic", func(c *gin.Context) {
		panic("boom-secret")
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panic", nil))

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	var body envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, 4001, body.Code)
	require.Equal(t, "SYSTEM_INTERNAL", body.ErrorKey)
	require.NotContains(t, rec.Body.String(), "boom-secret")
}

func TestCORSAllowsConfiguredOrigin(t *testing.T) {
	r := newTestRouter(discardLogger())
	r.GET("/ping", func(c *gin.Context) {
		response.OK(c, nil)
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, "http://localhost:5173", rec.Header().Get("Access-Control-Allow-Origin"))
	require.Equal(t, "true", rec.Header().Get("Access-Control-Allow-Credentials"))
	require.Contains(t, rec.Header().Get("Vary"), "Origin")
}

func TestCORSRejectsUnknownOrigin(t *testing.T) {
	r := newTestRouter(discardLogger())
	r.GET("/ping", func(c *gin.Context) {
		response.OK(c, nil)
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "http://evil.example.com")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
}

func TestCORSPreflightDoesNotReachHandler(t *testing.T) {
	r := newTestRouter(discardLogger())
	called := false
	r.POST("/ping", func(c *gin.Context) {
		called = true
	})

	req := httptest.NewRequest(http.MethodOptions, "/ping", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code)
	require.False(t, called)
}

func TestAccessLogRecordsRequest(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	r := newTestRouter(log)
	r.GET("/ping", func(c *gin.Context) {
		response.OK(c, nil)
	})

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(middleware.HeaderRequestID, "req-12345678")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.NotEmpty(t, lines)
	var entry map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[len(lines)-1]), &entry))
	require.Equal(t, "http_request", entry["msg"])
	require.Equal(t, "req-12345678", entry["request_id"])
	require.Equal(t, "/ping", entry["path"])
	require.Equal(t, float64(http.StatusOK), entry["status"])
	require.Equal(t, float64(0), entry["error_code"])
}

func TestAccessLogIncludesErrorCodeAndSlowRequest(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	r := gin.New()
	r.Use(
		middleware.RequestID(),
		middleware.AccessLog(log, time.Nanosecond),
		middleware.ErrorHandler(log),
	)
	r.GET("/fail", func(c *gin.Context) {
		time.Sleep(time.Millisecond)
		c.Error(apperr.ErrInvalidCredentials)
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/fail", nil))

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 2)
	var requestEntry map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &requestEntry))
	require.Equal(t, "http_request", requestEntry["msg"])
	require.Equal(t, float64(apperr.ErrInvalidCredentials.Code), requestEntry["error_code"])
	require.Equal(t, apperr.ErrInvalidCredentials.Key, requestEntry["error_key"])
	require.Equal(t, float64(http.StatusUnauthorized), requestEntry["status"])

	var slowEntry map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[1]), &slowEntry))
	require.Equal(t, "slow_request", slowEntry["msg"])
	require.Equal(t, float64(apperr.ErrInvalidCredentials.Code), slowEntry["error_code"])
}
