package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/common/validate"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/pose/dto"
	"lefit/backend/internal/pose/service"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) CurrentRuleConfig(c *gin.Context) {
	actionType := c.Query("action_type")
	result, err := h.svc.CurrentRuleConfig(c.Request.Context(), actionType)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) CreateSession(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.CreateSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	result, err := h.svc.CreateSession(c.Request.Context(), userID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, dto.SessionEnvelope{Session: *result})
}

func (h *Handler) GetSession(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	id, ok := sessionID(c)
	if !ok {
		return
	}
	result, err := h.svc.GetSession(c.Request.Context(), userID, id)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, dto.SessionEnvelope{Session: *result})
}

func (h *Handler) ReportEvents(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	id, ok := sessionID(c)
	if !ok {
		return
	}
	var req dto.ReportEventsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	result, err := h.svc.ReportEvents(c.Request.Context(), userID, id, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) Finish(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	id, ok := sessionID(c)
	if !ok {
		return
	}
	result, err := h.svc.FinishWithStatus(c.Request.Context(), userID, id, c.Query("incomplete") == "1")
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"report": result})
}

func (h *Handler) ListSessions(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	result, err := h.svc.ListSessions(
		c.Request.Context(),
		userID,
		c.Query("action_type"),
		page,
		size,
	)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) ListReports(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	result, err := h.svc.ListReports(
		c.Request.Context(),
		userID,
		c.Query("action_type"),
		page,
		size,
	)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) GetReport(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	id, ok := reportID(c)
	if !ok {
		return
	}
	result, err := h.svc.GetReport(c.Request.Context(), userID, id)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"report": result})
}

func (h *Handler) AdminListRuleConfigs(c *gin.Context) {
	result, err := h.svc.ListRuleConfigs(
		c.Request.Context(),
		c.Query("action_type"),
		c.Query("status"),
	)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"items": result})
}

func (h *Handler) AdminGetRuleConfig(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	result, err := h.svc.GetRuleConfig(c.Request.Context(), id)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) AdminCreateRuleConfig(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.RuleConfigCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	result, err := h.svc.CreateRuleConfig(c.Request.Context(), adminID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) AdminUpdateRuleConfig(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req dto.RuleConfigUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	result, err := h.svc.UpdateRuleConfig(c.Request.Context(), id, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) AdminPublishRuleConfig(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	result, err := h.svc.PublishRuleConfig(c.Request.Context(), id)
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
		c.Error(apperr.ErrPoseRuleConfigNotFound)
		return 0, false
	}
	return id, true
}

func sessionID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.Error(apperr.ErrPoseSessionNotFound)
		return 0, false
	}
	return id, true
}

func reportID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.Error(apperr.ErrPoseReportNotFound)
		return 0, false
	}
	return id, true
}
