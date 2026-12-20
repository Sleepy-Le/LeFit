package handler

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/common/validate"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/profile/dto"
	"lefit/backend/internal/profile/service"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) GetProfile(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	result, err := h.svc.GetProfile(c.Request.Context(), userID)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) SaveProfile(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.ProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	profile, err := h.svc.SaveProfile(c.Request.Context(), userID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"profile": profile})
}

func (h *Handler) UpdateTargets(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.TargetUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	profile, err := h.svc.UpdateTargets(c.Request.Context(), userID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"profile": profile})
}

func (h *Handler) UpdateInjuryStatus(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.InjuryStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	profile, err := h.svc.UpdateInjuryStatus(c.Request.Context(), userID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"profile": profile})
}

func (h *Handler) ListMetrics(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	from, err := parseTimeQuery(c.Query("from"), false)
	if err != nil {
		c.Error(invalidDate("from"))
		return
	}
	to, err := parseTimeQuery(c.Query("to"), true)
	if err != nil {
		c.Error(invalidDate("to"))
		return
	}
	result, err := h.svc.ListMetrics(c.Request.Context(), userID, page, size, from, to)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) CreateMetric(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.MetricRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	metric, err := h.svc.AppendMetric(c.Request.Context(), userID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"metric": metric})
}

func (h *Handler) ListConditions(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	items, err := h.svc.ListConditions(c.Request.Context(), userID)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"items": items})
}

func (h *Handler) CreateCondition(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.ConditionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	condition, err := h.svc.CreateCondition(c.Request.Context(), userID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"condition": condition})
}

func (h *Handler) UpdateCondition(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	conditionID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || conditionID == 0 {
		c.Error(apperr.ErrNotFound)
		return
	}
	var req dto.ConditionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	condition, err := h.svc.UpdateCondition(c.Request.Context(), userID, conditionID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"condition": condition})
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

func parseTimeQuery(raw string, endOfDay bool) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	if parsed, err := time.ParseInLocation("2006-01-02", raw, time.Local); err == nil {
		if endOfDay {
			parsed = parsed.Add(24*time.Hour - time.Millisecond)
		}
		return &parsed, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func invalidDate(field string) *apperr.Error {
	return apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
		{Field: field, Message: "时间格式应为 YYYY-MM-DD 或 RFC3339"},
	})
}
