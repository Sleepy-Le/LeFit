package plan

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/plan/service"
)

type InternalHandler struct {
	svc *service.Service
}

func NewInternal(svc *service.Service) *InternalHandler {
	return &InternalHandler{svc: svc}
}

func (h *InternalHandler) TrainingSummary(c *gin.Context) {
	userID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || userID == 0 {
		c.Error(apperr.ErrNotFound)
		return
	}
	summary, err := h.svc.TrainingSummary(c.Request.Context(), userID)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, summary)
}
