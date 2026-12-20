package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/common/validate"
	"lefit/backend/internal/equipment/model"
	"lefit/backend/internal/equipment/service"
)

func Filter(c *gin.Context, internal bool) (model.Filter, int, int, bool) {
	f := model.Filter{Muscle: c.Query("muscle"), Query: strings.TrimSpace(c.Query("query"))}
	category, err := optionalUint64(c.Query("category_id"))
	if err != nil || utf8.RuneCountInString(f.Query) > 100 || (f.Muscle != "" && !model.ValidMuscle(f.Muscle)) {
		c.Error(invalidQuery("filter"))
		return f, 0, 0, false
	}
	f.CategoryID = category
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	sizeText := c.DefaultQuery("size", "10")
	if internal {
		sizeText = c.DefaultQuery("limit", "3")
	}
	size, err2 := strconv.Atoi(sizeText)
	if err != nil || err2 != nil || size < 1 || page < 1 || page > 1000000 {
		c.Error(invalidQuery("page"))
		return f, 0, 0, false
	}
	if internal && size > 5 {
		size = 5
	}
	return f, page, size, true
}

func (h *Handler) catalog(c *gin.Context, public bool) {
	items, err := h.svc.Exercises(c.Request.Context(), public)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"items": items, "muscles": model.Muscles})
}

func (h *Handler) Catalog(c *gin.Context) { h.catalog(c, true) }

func (h *Handler) AdminCatalog(c *gin.Context) { h.catalog(c, false) }

func (h *Handler) SaveExercise(c *gin.Context) {
	if _, ok := currentUserID(c); !ok {
		return
	}
	var id uint64
	if c.Request.Method == http.MethodPut {
		var ok bool
		id, ok = pathID(c)
		if !ok {
			return
		}
	}
	var req model.ExerciseFields
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(validate.InvalidInput(err))
		return
	}
	item, err := h.svc.SaveExercise(c.Request.Context(), id, req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, gin.H{"exercise": item})
}

func (h *Handler) Alternatives(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var req *service.Limits
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 16384))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || req == nil || decoder.Decode(new(any)) != io.EOF || binding.Validator.ValidateStruct(req) != nil {
		c.Error(apperr.ErrInvalidInput)
		return
	}
	items, err := h.svc.Exercises(c.Request.Context(), true)
	if err != nil {
		c.Error(err)
		return
	}
	result, err := service.Alternatives(items, id, *req)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}
