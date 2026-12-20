package middleware_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	auditrepo "lefit/backend/internal/audit/repository"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/middleware"
)

type auditRecorder struct {
	entries []auditrepo.Entry
}

func (r *auditRecorder) Record(_ context.Context, entry auditrepo.Entry) error {
	r.entries = append(r.entries, entry)
	return nil
}

func newAuditRouter(recorder auditrepo.Recorder) *gin.Engine {
	return newAuditRouterWith(recorder, false, false)
}

func newAuditRouterWith(
	recorder auditrepo.Recorder,
	equipmentFail, userFail bool,
) *gin.Engine {
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := gin.New()
	engine.Use(middleware.RequestID(), middleware.ErrorHandler(log))
	group := engine.Group("/api/v1/admin")
	group.Use(middleware.AdminAudit(recorder, log))
	group.PUT("/equipment/:id/status", func(c *gin.Context) {
		c.Set(middleware.ContextUserIDKey, uint64(99))
		if equipmentFail {
			c.Error(apperr.ErrEquipmentNotFound)
			return
		}
		c.Status(http.StatusOK)
	})
	group.PUT("/users/:id/status", func(c *gin.Context) {
		c.Set(middleware.ContextUserIDKey, uint64(99))
		if userFail {
			c.Error(apperr.ErrAdminTargetNotUser)
			return
		}
		c.Status(http.StatusOK)
	})
	return engine
}

func TestAdminAuditRecordsSuccessfulWrite(t *testing.T) {
	recorder := &auditRecorder{}
	engine := newAuditRouter(recorder)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/admin/equipment/42/status", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, recorder.entries, 1)
	entry := recorder.entries[0]
	require.Equal(t, uint64(99), entry.ActorUserID)
	require.Equal(t, "equipment.status", entry.Action)
	require.Equal(t, "equipment", entry.TargetType)
	require.Equal(t, uint64(42), entry.TargetID)
	require.Equal(t, "success", entry.Result)
}

func TestAdminAuditRecordsFailedWrite(t *testing.T) {
	recorder := &auditRecorder{}
	engine := newAuditRouterWith(recorder, true, false)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/admin/equipment/7/status", nil))

	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Len(t, recorder.entries, 1)
	require.Equal(t, "failed", recorder.entries[0].Result)
	require.Contains(t, deref(recorder.entries[0].Detail), "EQUIPMENT_NOT_FOUND")
}

func TestAdminAuditSkipsUserStatusSuccessButRecordsFailure(t *testing.T) {
	recorder := &auditRecorder{}
	engine := newAuditRouter(recorder)

	success := httptest.NewRecorder()
	engine.ServeHTTP(success, httptest.NewRequest(http.MethodPut, "/api/v1/admin/users/5/status", nil))
	require.Empty(t, recorder.entries)

	failure := httptest.NewRecorder()
	engine2 := newAuditRouterWith(recorder, false, true)
	engine2.ServeHTTP(failure, httptest.NewRequest(http.MethodPut, "/api/v1/admin/users/5/status", nil))
	require.Len(t, recorder.entries, 1)
	require.Equal(t, "failed", recorder.entries[0].Result)
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
