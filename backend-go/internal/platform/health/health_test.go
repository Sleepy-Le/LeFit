package health_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"lefit/backend/internal/middleware"
	"lefit/backend/internal/platform/health"
)

type fakeChecker struct {
	name  string
	err   error
	calls int
}

func (f *fakeChecker) Name() string { return f.name }

func (f *fakeChecker) Check(context.Context) error {
	f.calls++
	return f.err
}

type envelope struct {
	Code     int            `json:"code"`
	ErrorKey string         `json:"error_key"`
	Data     map[string]any `json:"data"`
}

func newHealthRouter(checkers ...health.Checker) *gin.Engine {
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := health.New(log, checkers...)
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.ErrorHandler(log))
	r.GET("/healthz", h.Health)
	r.GET("/readyz", h.Ready)
	return r
}

func TestHealthzDoesNotTouchDependencies(t *testing.T) {
	checker := &fakeChecker{name: "mysql", err: errors.New("db must not be called")}
	r := newHealthRouter(checker)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	var body envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, 0, body.Code)
	require.Equal(t, "ok", body.Data["status"])
	require.Zero(t, checker.calls)
}

func TestReadyzReportsAllChecks(t *testing.T) {
	r := newHealthRouter(
		&fakeChecker{name: "mysql"},
		&fakeChecker{name: "postgres"},
		&fakeChecker{name: "oss"},
	)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	var body envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "ok", body.Data["status"])
	checks, ok := body.Data["checks"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "ok", checks["mysql"])
	require.Equal(t, "ok", checks["postgres"])
	require.Equal(t, "ok", checks["oss"])
}

func TestReadyzFailsWhenDraining(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	checker := &fakeChecker{name: "mysql"}
	h := health.New(log, checker).WithDrainCheck(func() bool { return true })
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.ErrorHandler(log))
	r.GET("/readyz", h.Ready)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	var body envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "SYSTEM_SHUTTING_DOWN", body.ErrorKey)
	require.Zero(t, checker.calls)
}

func TestReadyzFailsWithoutLeakingCause(t *testing.T) {
	r := newHealthRouter(
		&fakeChecker{name: "mysql", err: errors.New("dial tcp 10.0.0.1:3306 secret")},
		&fakeChecker{name: "postgres"},
		&fakeChecker{name: "oss"},
	)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	var body envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, 4002, body.Code)
	require.Equal(t, "SYSTEM_NOT_READY", body.ErrorKey)
	require.NotContains(t, rec.Body.String(), "dial tcp")
	require.NotContains(t, rec.Body.String(), "secret")
}

func TestReadyzFailsWhenOSSProbeFails(t *testing.T) {
	r := newHealthRouter(
		&fakeChecker{name: "mysql"},
		&fakeChecker{name: "postgres"},
		&fakeChecker{name: "oss", err: errors.New("oss probe failed")},
	)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	var body envelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "SYSTEM_NOT_READY", body.ErrorKey)
	require.NotContains(t, rec.Body.String(), "oss probe failed")
}
