package workout

import (
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"io"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/middleware"
	"net/http"
	"strconv"
)

type endpoint func(*gin.Context, uint64, uint64) (any, error)

func handle(fn endpoint) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := c.GetUint64(middleware.ContextUserIDKey)
		if uid == 0 {
			c.Error(apperr.ErrForbidden)
			return
		}
		var id uint64
		if raw := c.Param("id"); raw != "" {
			n, err := strconv.ParseUint(raw, 10, 64)
			if err != nil || n == 0 {
				c.Error(invalid)
				return
			}
			id = n
		}
		v, err := fn(c, uid, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = apperr.ErrNotFound
		}
		if err != nil {
			c.Error(err)
			return
		}
		response.OK(c, v)
	}
}
func decode(c *gin.Context, in any) bool {
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 16384))
	d.DisallowUnknownFields()
	return d.Decode(in) == nil && d.Decode(new(any)) == io.EOF
}
func Register(r gin.IRouter, s *Service) {
	registerCycles(r, s)
	g := r.Group("/workouts")
	g.GET("", handle(func(c *gin.Context, uid, _ uint64) (any, error) {
		return s.Overview(c.Request.Context(), uid, c.Query("date"))
	}))
	g.POST("", handle(func(c *gin.Context, uid, _ uint64) (any, error) {
		var input Start
		if !decode(c, &input) {
			return nil, invalid
		}
		return s.Start(c.Request.Context(), uid, input)
	}))
	g.GET("/:id", handle(func(c *gin.Context, uid, id uint64) (any, error) { return s.Get(c.Request.Context(), uid, id) }))
	g.POST("/:id/actions", handle(func(c *gin.Context, uid, id uint64) (any, error) {
		var input Command
		if !decode(c, &input) {
			return nil, invalid
		}
		return s.Change(c.Request.Context(), uid, id, input)
	}))
	g.GET("/moves/:id/history", handle(func(c *gin.Context, uid, id uint64) (any, error) { return s.History(c.Request.Context(), uid, id) }))
}
