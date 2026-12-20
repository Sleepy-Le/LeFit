package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
)

func (h *Handler) InternalSummary(c *gin.Context) {
	userID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || userID == 0 {
		c.Error(apperr.ErrNotFound)
		return
	}
	days, _ := strconv.Atoi(c.Query("days"))
	response.OK(c, h.svc.CheckinStats(c.Request.Context(), userID, days))
}
