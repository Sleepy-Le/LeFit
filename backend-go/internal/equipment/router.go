package equipment

import (
	"github.com/gin-gonic/gin"

	"lefit/backend/internal/equipment/handler"
)

func RegisterUserRoutes(r gin.IRouter, h *handler.Handler) {
	r.GET("/equipment-categories", h.ListCategories)
	r.GET("/equipment", h.ListEquipment)
	r.GET("/exercises", h.Catalog)
	r.POST("/exercises/:id/alternatives", h.Alternatives)
	r.GET("/equipment/:id", h.GetEquipment)
}

func RegisterAdminRoutes(r gin.IRouter, h *handler.Handler) {
	r.GET("/equipment-categories", h.AdminListCategories)
	r.POST("/equipment-categories", h.AdminCreateCategory)
	r.PUT("/equipment-categories/:id", h.AdminUpdateCategory)
	r.DELETE("/equipment-categories/:id", h.AdminDeleteCategory)
	r.GET("/equipment", h.AdminListEquipment)
	r.GET("/exercises", h.AdminCatalog)
	r.POST("/exercises", h.SaveExercise)
	r.PUT("/exercises/:id", h.SaveExercise)
	r.GET("/equipment/:id", h.AdminGetEquipment)
	r.POST("/equipment", h.AdminCreateEquipment)
	r.PUT("/equipment/:id", h.AdminUpdateEquipment)
	r.PUT("/equipment/:id/status", h.AdminUpdateStatus)
	r.DELETE("/equipment/:id", h.AdminDeleteEquipment)
}
