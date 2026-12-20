package profile

import (
	"github.com/gin-gonic/gin"
)

func RegisterInternalRoutes(r gin.IRouter, h *InternalHandler) {
	r.GET("/internal/v1/users/:id/ai-context", h.AIContext)
}
