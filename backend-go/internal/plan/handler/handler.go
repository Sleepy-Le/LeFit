package handler

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/plan/service"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) List(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var status *string
	if raw := strings.TrimSpace(c.Query("status")); raw != "" {
		status = &raw
	}
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	result, err := h.svc.List(c.Request.Context(), userID, status, page, size)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) Get(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	result, err := h.svc.Get(c.Request.Context(), userID, id)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) Adopt(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	result, err := h.svc.Adopt(c.Request.Context(), userID, id)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func currentUserID(c *gin.Context) (uint64, bool) {
	value, exists := c.Get(middleware.ContextUserIDKey)
	if !exists {
		c.Error(apperr.ErrForbidden)
		return 0, false
	}
	userID, ok := value.(uint64)
	if !ok || userID == 0 {
		c.Error(apperr.ErrForbidden)
		return 0, false
	}
	return userID, true
}

func pathID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.Error(apperr.ErrTrainingPlanNotFound)
		return 0, false
	}
	return id, true
}
