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
	"lefit/backend/internal/platform/lifecycle"
)

func newDrainRouter(state *lifecycle.DrainState) *gin.Engine {
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := gin.New()
	engine.Use(
		middleware.RequestID(),
		middleware.ErrorHandler(log),
		middleware.RejectWhenDraining(state),
	)
	engine.GET("/healthz", func(c *gin.Context) { c.Status(http.StatusOK) })
	engine.GET("/readyz", func(c *gin.Context) { c.Status(http.StatusOK) })
	engine.GET("/api", func(c *gin.Context) { c.Status(http.StatusOK) })
	return engine
}

func TestRejectWhenDraining(t *testing.T) {
	state := &lifecycle.DrainState{}
	engine := newDrainRouter(state)

	before := httptest.NewRecorder()
	engine.ServeHTTP(before, httptest.NewRequest(http.MethodGet, "/api", nil))
	require.Equal(t, http.StatusOK, before.Code)

	state.BeginDrain()

	after := httptest.NewRecorder()
	engine.ServeHTTP(after, httptest.NewRequest(http.MethodGet, "/api", nil))
	require.Equal(t, http.StatusServiceUnavailable, after.Code)
	require.Equal(t, "5", after.Header().Get("Retry-After"))
	require.Contains(t, after.Body.String(), "SYSTEM_SHUTTING_DOWN")

	health := httptest.NewRecorder()
	engine.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	require.Equal(t, http.StatusOK, health.Code)
}
