package file

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	fileservice "lefit/backend/internal/file/service"
)

type InternalHandler struct {
	svc *fileservice.Service
}

func NewInternal(svc *fileservice.Service) *InternalHandler {
	return &InternalHandler{svc: svc}
}

func (h *InternalHandler) ImageContent(c *gin.Context) {
	fileID, err := strconv.ParseUint(c.Param("file_id"), 10, 64)
	if err != nil || fileID == 0 {
		c.Error(apperr.ErrFileNotFound)
		return
	}
	file, reader, err := h.svc.OpenImageInternal(c.Request.Context(), fileID)
	if err != nil {
		c.Error(err)
		return
	}
	defer func() { _ = reader.Close() }()
	c.DataFromReader(200, file.SizeBytes, file.MimeType, reader, map[string]string{
		"Cache-Control":          "private, no-store",
		"X-Content-Type-Options": "nosniff",
	})
}

func RegisterInternalRoutes(r gin.IRouter, h *InternalHandler) {
	r.GET("/internal/v1/images/:file_id/content", h.ImageContent)
}
