package pose

import (
	"github.com/gin-gonic/gin"

	"lefit/backend/internal/pose/handler"
)

func RegisterRoutes(r gin.IRouter, h *handler.Handler, eventLimits ...gin.HandlerFunc) {
	group := r.Group("/pose")
	group.GET("/rule-configs/current", h.CurrentRuleConfig)
	group.POST("/sessions", h.CreateSession)
	group.GET("/sessions", h.ListSessions)
	group.GET("/sessions/:id", h.GetSession)
	group.POST("/sessions/:id/events", withLimits(eventLimits, h.ReportEvents)...)
	group.POST("/sessions/:id/finish", h.Finish)
	group.GET("/reports", h.ListReports)
	group.GET("/reports/:id", h.GetReport)
}

func withLimits(limits []gin.HandlerFunc, next gin.HandlerFunc) []gin.HandlerFunc {
	handlers := make([]gin.HandlerFunc, 0, len(limits)+1)
	for _, limit := range limits {
		if limit != nil {
			handlers = append(handlers, limit)
		}
	}
	return append(handlers, next)
}

func RegisterAdminRoutes(r gin.IRouter, h *handler.Handler) {
	group := r.Group("/pose/rule-configs")
	group.GET("", h.AdminListRuleConfigs)
	group.GET("/:id", h.AdminGetRuleConfig)
	group.POST("", h.AdminCreateRuleConfig)
	group.PUT("/:id", h.AdminUpdateRuleConfig)
	group.POST("/:id/publish", h.AdminPublishRuleConfig)
}
