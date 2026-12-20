package middleware

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestInternalAuthRejectsMissingAndWrongKey(t *testing.T) {
	engine := internalAuthEngine()

	for _, headers := range []map[string]string{
		{},
		{"X-Internal-Key": "wrong"},
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/internal/v1/ping", nil)
		for key, value := range headers {
			request.Header.Set(key, value)
		}
		engine.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusForbidden, recorder.Code)
		var body struct {
			Code     int    `json:"code"`
			ErrorKey string `json:"error_key"`
		}
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
		require.Equal(t, 1008, body.Code)
		require.Equal(t, "AUTH_FORBIDDEN", body.ErrorKey)
	}
}

func TestInternalAuthAcceptsCorrectKey(t *testing.T) {
	engine := internalAuthEngine()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/internal/v1/ping", nil)
	request.Header.Set("X-Internal-Key", "internal-secret")

	engine.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
}

func TestInternalSourceRejectsAndAllowsCIDRs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := gin.New()
	engine.Use(
		RequestID(),
		ErrorHandler(logger),
		InternalAuth("internal-secret"),
		InternalSource([]string{"127.0.0.1/32"}),
	)
	engine.GET("/internal/v1/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	rejected := httptest.NewRecorder()
	rejectedRequest := httptest.NewRequest(http.MethodGet, "/internal/v1/ping", nil)
	rejectedRequest.Header.Set("X-Internal-Key", "internal-secret")
	engine.ServeHTTP(rejected, rejectedRequest)
	require.Equal(t, http.StatusForbidden, rejected.Code)

	accepted := httptest.NewRecorder()
	acceptedRequest := httptest.NewRequest(http.MethodGet, "/internal/v1/ping", nil)
	acceptedRequest.RemoteAddr = "127.0.0.1:34567"
	acceptedRequest.Header.Set("X-Internal-Key", "internal-secret")
	engine.ServeHTTP(accepted, acceptedRequest)
	require.Equal(t, http.StatusOK, accepted.Code)
}

func internalAuthEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := gin.New()
	engine.Use(RequestID(), ErrorHandler(logger), InternalAuth("internal-secret"))
	engine.GET("/internal/v1/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	return engine
}
