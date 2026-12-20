package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/common/validate"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/user/dto"
	"lefit/backend/internal/user/service"
)

type AdminHandler struct {
	svc *service.AdminService
}

func NewAdmin(svc *service.AdminService) *AdminHandler {
	return &AdminHandler{svc: svc}
}

func (h *AdminHandler) List(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	status := c.Query("status")
	if status != "" && status != "active" && status != "disabled" {
		c.Error(apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
			{Field: "status", Message: "状态只能是 active 或 disabled"},
		}))
		return
	}
	result, err := h.svc.List(c.Request.Context(), page, size, status, c.Query("keyword"))
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *AdminHandler) UpdateStatus(c *gin.Context) {
	actorID, ok := contextUserID(c)
	if !ok {
		return
	}
	targetID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || targetID == 0 {
		c.Error(apperr.ErrAdminTargetNotUser)
		return
	}
	var req dto.UpdateStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	user, err := h.svc.UpdateStatus(c.Request.Context(), actorID, targetID, req.Status)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"user": user})
}

func contextUserID(c *gin.Context) (uint64, bool) {
	value, exists := c.Get(middleware.ContextUserIDKey)
	userID, ok := value.(uint64)
	if !exists || !ok || userID == 0 {
		c.Error(apperr.ErrTokenInvalid)
		return 0, false
	}
	return userID, true
}
