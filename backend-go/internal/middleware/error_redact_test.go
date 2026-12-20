package middleware_test

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/middleware"
)

func TestReleaseEventsOmitPrivateFields(t *testing.T) {
	var b bytes.Buffer
	r := newTestRouter(slog.New(slog.NewJSONHandler(&b, nil)))
	r.GET("/api/v1/admin/users/:id", func(c *gin.Context) { panic("MARKER") })
	r.POST("/api/v1/rights/actions", func(c *gin.Context) { c.Set("rights_operation", "close"); c.Status(200) })
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/users/MARKER?secret=MARKER", nil)
	req.Header.Set("Referer", "MARKER")
	r.ServeHTTP(w, req)
	require.Equal(t, 500, w.Code)
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/v1/rights/actions", nil))
	require.NotContains(t, b.String(), "MARKER")
	require.Contains(t, b.String(), `"purpose":"permission"`)
	require.Contains(t, b.String(), `"purpose":"closure"`)
}
func TestErrorHandlerDoesNotLogSensitiveCause(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	engine := gin.New()
	engine.Use(middleware.RequestID(), middleware.ErrorHandler(logger))
	engine.GET("/failure", func(c *gin.Context) {
		c.Error(apperr.ErrFileStorageUnavailable.WithCause(
			errors.New(`Head "https://oss.example/dev%2Fsecret.md?Signature=abc&OSSAccessKeyId=LTAIsecret"`),
		))
	})

	request := httptest.NewRequest(http.MethodGet, "/failure", nil)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)

	output := logs.String()
	require.Equal(t, http.StatusServiceUnavailable, recorder.Code)
	require.Contains(t, output, "FILE_STORAGE_UNAVAILABLE")
	require.Contains(t, output, "request_id")
	require.NotContains(t, output, "secret.md")
	require.NotContains(t, output, "Signature")
	require.NotContains(t, output, "LTAI")
}
