package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/checkin/dto"
	"lefit/backend/internal/checkin/service"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/common/validate"
	"lefit/backend/internal/middleware"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Recognize(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.RecognizeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	result, err := h.svc.Recognize(c.Request.Context(), userID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) Recalculate(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.RecalculateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	result, err := h.svc.Recalculate(c.Request.Context(), userID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) Confirm(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.ConfirmRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	result, err := h.svc.Confirm(c.Request.Context(), userID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"checkin": result})
}

func (h *Handler) ListByDate(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	date := c.Query("date")
	if date == "" {
		c.Error(apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
			{Field: "date", Message: "日期不能为空"},
		}))
		return
	}
	items, err := h.svc.ListByDate(c.Request.Context(), userID, date)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"items": items})
}

func (h *Handler) Get(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	checkinID, ok := pathID(c)
	if !ok {
		return
	}
	result, err := h.svc.Get(c.Request.Context(), userID, checkinID)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"checkin": result})
}

func (h *Handler) SaveLayout(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	checkinID, ok := pathID(c)
	if !ok {
		return
	}
	var req dto.LayoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperr.ErrFoodItemLayoutInvalid.WithFields(validate.Fields(err)))
		return
	}
	result, err := h.svc.SaveLayout(c.Request.Context(), userID, checkinID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"checkin": result})
}

func (h *Handler) Summary(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	date := c.Query("date")
	if date == "" {
		c.Error(apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
			{Field: "date", Message: "日期不能为空"},
		}))
		return
	}
	result, err := h.svc.Summary(c.Request.Context(), userID, date)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) Calendar(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	month := c.Query("month")
	if month == "" {
		c.Error(apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
			{Field: "month", Message: "月份不能为空"},
		}))
		return
	}
	items, err := h.svc.Calendar(c.Request.Context(), userID, month)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"items": items})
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
		c.Error(apperr.ErrFoodCheckinNotFound)
		return 0, false
	}
	return id, true
}

func (h *Handler) Entry(c *gin.Context) {
	u, ok := currentUserID(c)
	if !ok {
		return
	}
	var id uint64
	if c.Request.Method == "PUT" {
		id, ok = pathID(c)
		if !ok {
			return
		}
	}
	var r dto.EntryRequest
	if err := c.ShouldBindJSON(&r); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	result, err := h.svc.SaveEntry(c.Request.Context(), u, id, r)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"checkin": result})
}

func (h *Handler) Delete(c *gin.Context) {
	u, ok := currentUserID(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), u, id); err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}
