package checkin

import (
	"github.com/gin-gonic/gin"

	"lefit/backend/internal/checkin/handler"
)

func RegisterRoutes(r gin.IRouter, h *handler.Handler) {
	group := r.Group("/food")
	group.POST("/recognitions", h.Recognize)
	group.POST("/recognitions/recalculate", h.Recalculate)
	group.POST("/checkins", h.Confirm)
	group.POST("/checkins/manual", h.Entry)
	group.PUT("/checkins/:id", h.Entry)
	group.DELETE("/checkins/:id", h.Delete)
	group.GET("/checkins", h.ListByDate)
	group.GET("/checkins/:id", h.Get)
	group.PUT("/checkins/:id/layout", h.SaveLayout)
	group.GET("/summary", h.Summary)
	group.GET("/calendar", h.Calendar)
}
func RegisterInternalRoutes(r gin.IRouter, h *handler.Handler) {
	r.GET("/internal/v1/users/:id/checkin-summary", h.InternalSummary)
}
