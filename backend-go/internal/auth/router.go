package auth

import (
	"github.com/gin-gonic/gin"

	"lefit/backend/internal/auth/handler"
)

type RouteLimits struct {
	Refresh  gin.HandlerFunc
	Login    gin.HandlerFunc
	Register gin.HandlerFunc
}

func RegisterRoutes(r gin.IRouter, h *handler.Handler, limits ...RouteLimits) {
	var configured RouteLimits
	if len(limits) > 0 {
		configured = limits[0]
	}
	group := r.Group("/api/v1/auth")
	group.POST("/register", withLimit(configured.Register, h.Register)...)
	group.POST("/login", withLimit(configured.Login, h.Login)...)
	group.POST("/refresh", withLimit(configured.Refresh, h.Refresh)...)
	group.POST("/logout", h.Logout)
}

func withLimit(limit gin.HandlerFunc, next gin.HandlerFunc) []gin.HandlerFunc {
	if limit == nil {
		return []gin.HandlerFunc{next}
	}
	return []gin.HandlerFunc{limit, next}
}
