package profile

import (
	"github.com/gin-gonic/gin"

	"lefit/backend/internal/profile/handler"
)

func RegisterRoutes(r gin.IRouter, h *handler.Handler) {
	group := r.Group("/profile")
	group.GET("", h.GetProfile)
	group.PUT("", h.SaveProfile)
	group.PUT("/injury-status", h.UpdateInjuryStatus)
	group.PUT("/targets", h.UpdateTargets)
	group.GET("/body-metrics", h.ListMetrics)
	group.POST("/body-metrics", h.CreateMetric)
	group.GET("/conditions", h.ListConditions)
	group.POST("/conditions", h.CreateCondition)
	group.PUT("/conditions/:id", h.UpdateCondition)
}
