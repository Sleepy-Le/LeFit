package handler

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/common/validate"
	filemodel "lefit/backend/internal/file/model"
	fileservice "lefit/backend/internal/file/service"
	"lefit/backend/internal/knowledge/dto"
	"lefit/backend/internal/knowledge/service"
	"lefit/backend/internal/middleware"
)

type Handler struct {
	svc   *service.Service
	files *fileservice.Service
}

func New(svc *service.Service, files *fileservice.Service) *Handler {
	return &Handler{svc: svc, files: files}
}

func (h *Handler) UploadDocument(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.UploadDocumentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	if _, err := h.files.RequireReadyFile(
		c.Request.Context(), adminID, req.FileID, filemodel.KindDocument,
	); err != nil {
		c.Error(err)
		return
	}
	sourceName := strings.TrimSpace(req.SourceName)
	if sourceName == "" {
		sourceName = strings.TrimSpace(req.Title)
	}
	meta := dto.UploadMetadata{
		Title:      strings.TrimSpace(req.Title),
		SourceName: sourceName,
		Tags:       req.Tags,
	}
	document, err := h.svc.CreateDocument(c.Request.Context(), adminID, meta, req.FileID)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"document": document})
}

func (h *Handler) AddVersion(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	documentID, ok := pathID(c)
	if !ok {
		return
	}
	var req dto.AddVersionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	if _, err := h.files.RequireReadyFile(
		c.Request.Context(), adminID, req.FileID, filemodel.KindDocument,
	); err != nil {
		c.Error(err)
		return
	}
	document, err := h.svc.CreateVersion(c.Request.Context(), documentID, req.FileID)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"document": document})
}

func (h *Handler) ListDocuments(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	status := optionalString(c.Query("status"))
	result, err := h.svc.ListDocuments(c.Request.Context(), status, c.Query("keyword"), page, size)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) GetDocument(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	document, err := h.svc.GetDocument(c.Request.Context(), id)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"document": document})
}

func (h *Handler) PublishVersion(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	version, err := strconv.ParseUint(c.Param("version"), 10, 32)
	if err != nil || version == 0 {
		c.Error(apperr.ErrKnowledgeVersionNotFound)
		return
	}
	document, err := h.svc.PublishVersion(c.Request.Context(), id, uint32(version))
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"document": document})
}

func (h *Handler) UnpublishDocument(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	document, err := h.svc.UnpublishDocument(c.Request.Context(), id)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"document": document})
}

func (h *Handler) DeleteDocument(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteDocument(c.Request.Context(), id); err != nil {
		c.Error(err)
		return
	}
	response.OK(c, nil)
}

func (h *Handler) ListTasks(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	documentID, err := optionalUint64(c.Query("document_id"))
	if err != nil {
		c.Error(invalidQuery("document_id"))
		return
	}
	status := optionalString(c.Query("status"))
	result, err := h.svc.ListTasks(c.Request.Context(), documentID, status, page, size)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) RetryTask(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	task, err := h.svc.RetryTask(c.Request.Context(), id)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"task": task})
}

func currentUserID(c *gin.Context) (uint64, bool) {
	value, exists := c.Get(middleware.ContextUserIDKey)
	userID, ok := value.(uint64)
	if !exists || !ok || userID == 0 {
		c.Error(apperr.ErrTokenInvalid)
		return 0, false
	}
	return userID, true
}

func pathID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.Error(apperr.ErrNotFound)
		return 0, false
	}
	return id, true
}

func optionalUint64(raw string) (*uint64, error) {
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || value == 0 {
		return nil, strconv.ErrSyntax
	}
	return &value, nil
}

func optionalString(raw string) *string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	return &raw
}

func invalidQuery(field string) *apperr.Error {
	return apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
		{Field: field, Message: "查询参数格式不正确"},
	})
}
