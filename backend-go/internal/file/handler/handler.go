package handler

import (
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/common/validate"
	"lefit/backend/internal/file/dto"
	"lefit/backend/internal/file/service"
	"lefit/backend/internal/middleware"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Presign(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.PresignRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	role, _ := c.Get(middleware.ContextUserRoleKey)
	roleCode, _ := role.(string)
	if !purposeAllowed(req.Purpose, roleCode) {
		c.Error(apperr.ErrForbidden)
		return
	}
	result, err := h.svc.Presign(c.Request.Context(), userID, req)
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
	fileID, ok := pathFileID(c)
	if !ok {
		return
	}
	var req dto.ConfirmRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.Error(validate.InvalidInput(err))
		return
	}
	result, err := h.svc.Confirm(c.Request.Context(), userID, fileID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) SignURL(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	fileID, ok := pathFileID(c)
	if !ok {
		return
	}
	ttlSeconds, err := optionalTTL(c.Query("ttl_seconds"))
	if err != nil {
		c.Error(apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
			{Field: "ttl_seconds", Message: "有效期格式不正确"},
		}))
		return
	}
	role, _ := c.Get(middleware.ContextUserRoleKey)
	roleCode, _ := role.(string)
	result, err := h.svc.SignURL(
		c.Request.Context(),
		userID,
		fileID,
		roleCode == "ADMIN",
		ttlSeconds,
	)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) Delete(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	fileID, ok := pathFileID(c)
	if !ok {
		return
	}
	role, _ := c.Get(middleware.ContextUserRoleKey)
	roleCode, _ := role.(string)
	if err := h.svc.Delete(c.Request.Context(), userID, fileID, roleCode == "ADMIN"); err != nil {
		c.Error(err)
		return
	}
	response.OK(c, nil)
}

func (h *Handler) EnsureSticker(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.StickerEnsureRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	sticker, err := h.svc.EnsureSticker(
		c.Request.Context(),
		userID,
		req.OriginalFileID,
		req.StickerStyle,
	)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{
		"original_file_id": req.OriginalFileID,
		"sticker":          sticker,
	})
}

func (h *Handler) StickerStatus(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	stickerID, ok := pathFileID(c)
	if !ok {
		return
	}
	sticker, err := h.svc.StickerStatus(c.Request.Context(), userID, stickerID)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"sticker": sticker})
}

func (h *Handler) RetrySticker(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	stickerID, ok := pathFileID(c)
	if !ok {
		return
	}
	sticker, err := h.svc.RetrySticker(c.Request.Context(), userID, stickerID)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"sticker": sticker})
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

func pathFileID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.Error(apperr.ErrFileNotFound)
		return 0, false
	}
	return id, true
}

func optionalTTL(raw string) (time.Duration, error) {
	if raw == "" {
		return 0, nil
	}
	seconds, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || seconds <= 0 || seconds > 900 {
		return 0, strconv.ErrSyntax
	}
	return time.Duration(seconds) * time.Second, nil
}

func purposeAllowed(purpose, role string) bool {
	switch purpose {
	case service.PurposeEquipmentImage, service.PurposeKnowledgeDocument:
		return role == "ADMIN"
	case service.PurposeLifeImage, service.PurposeFoodImage, service.PurposeChatImage:
		return role == "USER" || role == "ADMIN"
	default:
		return false
	}
}
