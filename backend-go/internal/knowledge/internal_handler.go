package knowledge

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	fileservice "lefit/backend/internal/file/service"
	"lefit/backend/internal/knowledge/repository"
)

type InternalHandler struct {
	repo  repository.Repository
	files *fileservice.Service
}

func NewInternal(repo repository.Repository, files *fileservice.Service) *InternalHandler {
	return &InternalHandler{repo: repo, files: files}
}

func (h *InternalHandler) State(c *gin.Context) {
	version, documents, err := h.repo.PublishedState(c.Request.Context())
	if err != nil {
		c.Error(apperr.ErrInternal.WithCause(err))
		return
	}
	response.OK(c, gin.H{"version": version, "documents": documents})
}

func (h *InternalHandler) File(c *gin.Context) {
	fileID, err := strconv.ParseUint(c.Param("file_id"), 10, 64)
	if err != nil || fileID == 0 {
		c.Error(apperr.ErrFileNotFound)
		return
	}
	referenced, err := h.repo.IsFileReferenced(c.Request.Context(), fileID)
	if err != nil {
		c.Error(apperr.ErrInternal.WithCause(err))
		return
	}
	if !referenced {
		c.Error(apperr.ErrFileNotFound)
		return
	}
	file, reader, err := h.files.OpenInternal(c.Request.Context(), fileID)
	if err != nil {
		c.Error(err)
		return
	}
	defer func() { _ = reader.Close() }()
	c.DataFromReader(200, file.SizeBytes, file.MimeType, reader, map[string]string{
		"Cache-Control":          "private, max-age=300",
		"X-Content-Type-Options": "nosniff",
	})
}
