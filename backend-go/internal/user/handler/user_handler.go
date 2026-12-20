package handler

import (
	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/middleware"
	usermodel "lefit/backend/internal/user/model"
)

type Handler struct{}

func New() *Handler {
	return &Handler{}
}

func (h *Handler) Me(c *gin.Context) {
	value, exists := c.Get(middleware.ContextUserKey)
	user, ok := value.(*usermodel.User)
	if !exists || !ok {
		c.Error(apperr.ErrTokenInvalid)
		return
	}
	response.OK(c, gin.H{
		"id":       user.ID,
		"username": user.Username,
		"email":    user.Email,
		"role":     user.RoleCode(),
		"status":   user.Status,
	})
}
