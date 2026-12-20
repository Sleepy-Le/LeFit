package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/chat/dto"
	"lefit/backend/internal/chat/service"
	chatstream "lefit/backend/internal/chat/stream"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/common/validate"
	"lefit/backend/internal/middleware"
)

type Handler struct {
	svc      *service.Service
	registry *chatstream.Registry
}

func New(svc *service.Service, registries ...*chatstream.Registry) *Handler {
	var registry *chatstream.Registry
	if len(registries) > 0 {
		registry = registries[0]
	}
	return &Handler{svc: svc, registry: registry}
}

func (h *Handler) CreateSession(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	session, err := h.svc.CreateSession(c.Request.Context(), userID)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"session": session})
}

func (h *Handler) ListSessions(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	archived := false
	if raw := c.Query("archived"); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			c.Error(invalidQuery("archived"))
			return
		}
		archived = value
	}
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	result, err := h.svc.ListSessions(c.Request.Context(), userID, archived, page, size)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) GetSession(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	sessionID, ok := pathID(c)
	if !ok {
		return
	}
	session, err := h.svc.GetSession(c.Request.Context(), userID, sessionID)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"session": session})
}

func (h *Handler) UpdateSession(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	sessionID, ok := pathID(c)
	if !ok {
		return
	}
	var req dto.SessionUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	session, err := h.svc.UpdateSession(c.Request.Context(), userID, sessionID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"session": session})
}

func (h *Handler) DeleteSession(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	sessionID, ok := pathID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteSession(c.Request.Context(), userID, sessionID, response.RequestID(c)); err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

func (h *Handler) ListMessages(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	sessionID, ok := pathID(c)
	if !ok {
		return
	}
	var beforeID *uint64
	if raw := c.Query("before_id"); raw != "" {
		value, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || value == 0 {
			c.Error(apperr.ErrChatInvalidCursor)
			return
		}
		beforeID = &value
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	result, err := h.svc.ListMessages(c.Request.Context(), userID, sessionID, beforeID, limit)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func currentUserID(c *gin.Context) (uint64, bool) {
	value, exists := c.Get(middleware.ContextUserIDKey)
	userID, ok := value.(uint64)
	if !exists || !ok || userID == 0 {
		c.Error(apperr.ErrTokenInvalid)
		return 0, false
	}
	if c.GetString(middleware.ContextUserRoleKey) != "USER" {
		c.Error(apperr.ErrForbidden)
		return 0, false
	}
	c.Header("Cache-Control", "private, no-store")
	return userID, true
}

func pathID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.Error(apperr.ErrChatSessionNotFound)
		return 0, false
	}
	return id, true
}

func invalidQuery(field string) *apperr.Error {
	return apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
		{Field: field, Message: "查询参数格式不正确"},
	})
}
