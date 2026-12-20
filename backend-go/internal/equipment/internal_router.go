package equipment

import (
	"github.com/gin-gonic/gin"
)

func RegisterInternalRoutes(r gin.IRouter, h *InternalHandler) {
	r.GET("/internal/v1/exercises/published", h.Exercises)
	r.GET("/internal/v1/equipment/published", h.ListPublished)
	r.GET("/internal/v1/equipment/published/:id", h.GetPublished)
}
