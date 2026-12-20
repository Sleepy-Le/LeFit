package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	auditrepo "lefit/backend/internal/audit/repository"
	"lefit/backend/internal/common/apperr"
)

type auditRoute struct {
	action      string
	targetType  string
	skipSuccess bool
}

var adminAuditRoutes = map[string]auditRoute{
	"POST /api/v1/admin/exercises":                                         {action: "exercise.create", targetType: "exercise"},
	"PUT /api/v1/admin/exercises/:id":                                      {action: "exercise.update", targetType: "exercise"},
	"POST /api/v1/admin/equipment-categories":                              {action: "equipment.category.create", targetType: "equipment_category"},
	"PUT /api/v1/admin/equipment-categories/:id":                           {action: "equipment.category.update", targetType: "equipment_category"},
	"DELETE /api/v1/admin/equipment-categories/:id":                        {action: "equipment.category.delete", targetType: "equipment_category"},
	"POST /api/v1/admin/equipment":                                         {action: "equipment.create", targetType: "equipment"},
	"PUT /api/v1/admin/equipment/:id":                                      {action: "equipment.update", targetType: "equipment"},
	"PUT /api/v1/admin/equipment/:id/status":                               {action: "equipment.status", targetType: "equipment"},
	"DELETE /api/v1/admin/equipment/:id":                                   {action: "equipment.delete", targetType: "equipment"},
	"POST /api/v1/admin/knowledge/documents":                               {action: "knowledge.document.upload", targetType: "knowledge_document"},
	"POST /api/v1/admin/knowledge/documents/:id/versions":                  {action: "knowledge.version.add", targetType: "knowledge_document"},
	"POST /api/v1/admin/knowledge/documents/:id/versions/:version/publish": {action: "knowledge.version.publish", targetType: "knowledge_document"},
	"POST /api/v1/admin/knowledge/documents/:id/unpublish":                 {action: "knowledge.document.unpublish", targetType: "knowledge_document"},
	"DELETE /api/v1/admin/knowledge/documents/:id":                         {action: "knowledge.document.delete", targetType: "knowledge_document"},
	"POST /api/v1/admin/knowledge/tasks/:id/retry":                         {action: "knowledge.task.retry", targetType: "knowledge_task"},
	"POST /api/v1/admin/pose/rule-configs":                                 {action: "pose.rule.create", targetType: "pose_rule"},
	"PUT /api/v1/admin/pose/rule-configs/:id":                              {action: "pose.rule.update", targetType: "pose_rule"},
	"POST /api/v1/admin/pose/rule-configs/:id/publish":                     {action: "pose.rule.publish", targetType: "pose_rule"},
	"PUT /api/v1/admin/users/:id/status":                                   {action: "user.status", targetType: "user", skipSuccess: true},
}

func AdminAudit(recorder auditrepo.Recorder, log *slog.Logger) gin.HandlerFunc {
	if log == nil {
		log = slog.Default()
	}
	return func(c *gin.Context) {
		c.Next()
		if recorder == nil {
			return
		}
		switch c.Request.Method {
		case "GET", "HEAD", "OPTIONS":
			return
		}
		route, ok := adminAuditRoutes[c.Request.Method+" "+c.FullPath()]
		if !ok {
			return
		}

		result := "success"
		errorKey := ""
		statusCode := c.Writer.Status()
		if len(c.Errors) > 0 {
			result = "failed"
			var appErr *apperr.Error
			if errors.As(c.Errors.Last().Err, &appErr) {
				errorKey = appErr.Key
				statusCode = appErr.HTTPStatus
			}
		} else if statusCode >= 400 {
			result = "failed"
		}
		if route.skipSuccess && result == "success" {
			return
		}

		var actorID uint64
		if value, exists := c.Get(ContextUserIDKey); exists {
			actorID, _ = value.(uint64)
		}
		targetID, _ := strconv.ParseUint(c.Param("id"), 10, 64)
		detail, _ := json.Marshal(map[string]any{
			"method":    c.Request.Method,
			"path":      c.FullPath(),
			"status":    statusCode,
			"error_key": errorKey,
		})
		detailText := string(detail)

		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 2*time.Second)
		defer cancel()
		if err := recorder.Record(ctx, auditrepo.Entry{
			ActorUserID: actorID,
			Action:      route.action,
			TargetType:  route.targetType,
			TargetID:    targetID,
			Result:      result,
			Detail:      &detailText,
		}); err != nil {
			log.Warn(
				"write admin audit failed",
				"request_id", c.GetString("request_id"),
				"action", route.action,
				"error", apperr.LogValue(err),
			)
		}
	}
}
