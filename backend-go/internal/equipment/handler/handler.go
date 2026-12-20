package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/common/validate"
	"lefit/backend/internal/equipment/dto"
	"lefit/backend/internal/equipment/service"
	"lefit/backend/internal/middleware"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) ListCategories(c *gin.Context) {
	items, err := h.svc.ListCategories(c.Request.Context())
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"items": items})
}

func (h *Handler) ListEquipment(c *gin.Context) {
	filter, page, size, ok := Filter(c, false)
	if !ok {
		return
	}
	result, err := h.svc.Search(c.Request.Context(), filter, page, size)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) GetEquipment(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	result, err := h.svc.GetPublished(c.Request.Context(), id)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"equipment": result})
}

func (h *Handler) AdminListCategories(c *gin.Context) {
	items, err := h.svc.ListAllCategories(c.Request.Context())
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"items": items})
}

func (h *Handler) AdminCreateCategory(c *gin.Context) {
	var req dto.CategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	category, err := h.svc.CreateCategory(c.Request.Context(), req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"category": category})
}

func (h *Handler) AdminUpdateCategory(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req dto.CategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	category, err := h.svc.UpdateCategory(c.Request.Context(), id, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"category": category})
}

func (h *Handler) AdminDeleteCategory(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteCategory(c.Request.Context(), id); err != nil {
		c.Error(err)
		return
	}
	response.OK(c, nil)
}

func (h *Handler) AdminListEquipment(c *gin.Context) {
	status, err := optionalStatus(c.Query("status"))
	if err != nil {
		c.Error(invalidQuery("status"))
		return
	}
	categoryID, err := optionalUint64(c.Query("category_id"))
	if err != nil {
		c.Error(invalidQuery("category_id"))
		return
	}
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("size"))
	result, err := h.svc.ListAll(c.Request.Context(), status, categoryID, page, size)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *Handler) AdminGetEquipment(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	result, err := h.svc.GetAny(c.Request.Context(), id)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"equipment": result})
}

func (h *Handler) AdminCreateEquipment(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var req dto.EquipmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	result, err := h.svc.CreateEquipment(c.Request.Context(), adminID, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"equipment": result})
}

func (h *Handler) AdminUpdateEquipment(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req dto.EquipmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	result, err := h.svc.UpdateEquipment(c.Request.Context(), adminID, id, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"equipment": result})
}

func (h *Handler) AdminUpdateStatus(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req dto.StatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	result, err := h.svc.UpdateStatus(c.Request.Context(), id, req.Status)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"equipment": result})
}

func (h *Handler) AdminDeleteEquipment(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteEquipment(c.Request.Context(), id); err != nil {
		c.Error(err)
		return
	}
	response.OK(c, nil)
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
		c.Error(apperr.ErrNotFound)
		return 0, false
	}
	return id, true
}

func optionalUint64(raw string) (*uint64, error) {
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || value == 0 {
		return nil, strconv.ErrSyntax
	}
	return &value, nil
}

func optionalStatus(raw string) (*string, error) {
	if raw == "" {
		return nil, nil
	}
	if raw != "draft" && raw != "published" {
		return nil, strconv.ErrSyntax
	}
	return &raw, nil
}

func invalidQuery(field string) *apperr.Error {
	return apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
		{Field: field, Message: "查询参数格式不正确"},
	})
}
