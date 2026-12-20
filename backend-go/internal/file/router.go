package file

import (
	"github.com/gin-gonic/gin"

	"lefit/backend/internal/file/handler"
)

func RegisterRoutes(protected gin.IRouter, h *handler.Handler) {
	protected.POST("/files/presign", h.Presign)
	protected.POST("/files/:id/confirm", h.Confirm)
	protected.GET("/files/:id/url", h.SignURL)
	protected.DELETE("/files/:id", h.Delete)
}

func RegisterStickerRoutes(protected gin.IRouter, h *handler.Handler) {
	group := protected.Group("/food/stickers")
	group.POST("", h.EnsureSticker)
	group.GET("/:id", h.StickerStatus)
	group.POST("/:id/retry", h.RetrySticker)
}
