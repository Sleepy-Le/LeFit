package journal

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/middleware"
)

type Polisher interface {
	PolishJournal(context.Context, string, ai.JournalFacts) (string, error)
}

type service struct {
	db     *gorm.DB
	client Polisher
}

func Register(r gin.IRouter, db *gorm.DB, client Polisher) {
	s := service{db, client}
	g := r.Group("/food/journal")
	g.GET("", s.endpoint(s.month))
	g.GET("/:date", s.endpoint(s.read))
	g.PUT("/:date", s.endpoint(s.save))
	g.POST("/:date/polish", s.endpoint(s.polish))
}

type endpoint func(*gin.Context, *gorm.DB, uint64, string) (any, error)

func (s service) endpoint(fn endpoint) gin.HandlerFunc {
	return func(c *gin.Context) {
		value, _ := c.Get(middleware.ContextUserIDKey)
		uid, _ := value.(uint64)
		if uid == 0 {
			c.Error(apperr.ErrTokenInvalid)
			return
		}
		day, layout := c.Param("date"), time.DateOnly
		if day == "" {
			day, layout = c.Query("month"), "2006-01"
		}
		t, err := time.ParseInLocation(layout, day, time.FixedZone("Asia/Shanghai", 8*3600))
		if err != nil || t.Year() < 1000 {
			c.Error(apperr.ErrInvalidInput)
			return
		}
		data, err := fn(c, s.db.WithContext(c.Request.Context()), uid, day)
		if err != nil {
			c.Error(err)
			return
		}
		response.OK(c, data)
	}
}
