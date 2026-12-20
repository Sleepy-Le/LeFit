package plan

import (
	"github.com/gin-gonic/gin"

	"lefit/backend/internal/plan/handler"
)

func RegisterRoutes(r gin.IRouter, h *handler.Handler) {
	group := r.Group("/training-plans")
	group.GET("", h.List)
	group.GET("/:id", h.Get)
	group.POST("/:id/adopt", h.Adopt)
}
