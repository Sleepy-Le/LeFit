package knowledge

import (
	"github.com/gin-gonic/gin"

	"lefit/backend/internal/knowledge/handler"
)

func RegisterAdminRoutes(r gin.IRouter, h *handler.Handler) {
	group := r.Group("/knowledge")
	group.POST("/documents", h.UploadDocument)
	group.GET("/documents", h.ListDocuments)
	group.GET("/documents/:id", h.GetDocument)
	group.POST("/documents/:id/versions", h.AddVersion)
	group.POST("/documents/:id/versions/:version/publish", h.PublishVersion)
	group.POST("/documents/:id/unpublish", h.UnpublishDocument)
	group.DELETE("/documents/:id", h.DeleteDocument)
	group.GET("/tasks", h.ListTasks)
	group.POST("/tasks/:id/retry", h.RetryTask)
}

func RegisterInternalRoutes(r gin.IRouter, h *InternalHandler) {
	r.GET("/internal/v1/knowledge/state", h.State)
	r.GET("/internal/v1/knowledge/files/:file_id", h.File)
}
