package user

import (
	"github.com/gin-gonic/gin"

	"lefit/backend/internal/user/handler"
)

func RegisterAdminRoutes(r gin.IRouter, h *handler.AdminHandler) {
	r.GET("/users", h.List)
	r.PUT("/users/:id/status", h.UpdateStatus)
}
