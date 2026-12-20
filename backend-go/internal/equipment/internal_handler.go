package equipment

import (
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/equipment/handler"
	"lefit/backend/internal/equipment/model"
	"lefit/backend/internal/equipment/service"
)

type InternalHandler struct {
	svc *service.Service
}

func NewInternal(svc *service.Service) *InternalHandler {
	return &InternalHandler{svc: svc}
}

func (h *InternalHandler) ListPublished(c *gin.Context) {
	filter, page, size, ok := handler.Filter(c, true)
	if !ok {
		return
	}
	result, err := h.svc.SearchDetails(c.Request.Context(), filter, page, size)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, result)
}

func (h *InternalHandler) GetPublished(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.Error(apperr.ErrEquipmentNotFound)
		return
	}
	item, err := h.svc.GetPublished(c.Request.Context(), id)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, item)
}

// A bodyweight exercise may have no equipment. Keep these results separate
// so that an exercise ID is never interpreted as a machine ID.
func (h *InternalHandler) Exercises(c *gin.Context) {
	f, page, size, ok := handler.Filter(c, true)
	if !ok {
		return
	}
	if f.CategoryID != nil {
		c.Error(apperr.ErrInvalidInput)
		return
	}
	all, err := h.svc.Exercises(c.Request.Context(), true)
	if err != nil {
		c.Error(err)
		return
	}
	term := strings.ToLower(f.Query)
	matches := []model.Exercise{}
	codes := model.MuscleCodes(term)
	for _, x := range all {
		hasMuscle := func(m string) bool {
			return slices.Contains(x.PrimaryMuscles, m) || slices.Contains(x.SecondaryMuscles, m)
		}
		if f.Muscle != "" && !hasMuscle(f.Muscle) {
			continue
		}
		named := slices.ContainsFunc(append([]string{x.Name}, x.Aliases...), func(word string) bool {
			word = strings.ToLower(strings.TrimSpace(word))
			return word != "" && (strings.Contains(word, term) || strings.Contains(term, word))
		})
		if named || slices.ContainsFunc(codes, hasMuscle) {
			matches = append(matches, x)
		}
	}
	start := min((page-1)*size, len(matches))
	response.OK(c, gin.H{"items": matches[start:min(start+size, len(matches))], "total": len(matches), "page": page, "size": size})
}
