package chat

import (
	"github.com/gin-gonic/gin"

	"lefit/backend/internal/chat/handler"
)

func RegisterRoutes(r gin.IRouter, h *handler.Handler, streamLimits ...gin.HandlerFunc) {
	group := r.Group("/chat")
	group.POST("/sessions", h.CreateSession)
	group.GET("/sessions", h.ListSessions)
	group.GET("/sessions/:id", h.GetSession)
	group.PATCH("/sessions/:id", h.UpdateSession)
	group.DELETE("/sessions/:id", h.DeleteSession)
	group.GET("/sessions/:id/messages", h.ListMessages)
	group.POST("/sessions/:id/messages", withLimits(streamLimits, h.StreamMessage)...)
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
