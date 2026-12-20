package handler

import (
	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/response"
)

func (h *Handler) AdminPing(c *gin.Context) {
	response.OK(c, gin.H{"pong": true})
}
