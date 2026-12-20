package daily

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/middleware"
)

func Register(protected gin.IRouter, s *Service) {
	protected.GET("/daily-state/:date", s.handle(false))
	protected.PUT("/daily-state/:date", s.handle(false))
}
func RegisterInternal(internal gin.IRouter, s *Service) {
	internal.GET("/internal/v1/users/:id/daily-state", s.handle(true))
}

func (s *Service) handle(internal bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		uid, date := c.GetUint64(middleware.ContextUserIDKey), c.Param("date")
		if internal {
			id, err := strconv.ParseUint(c.Param("id"), 10, 64)
			if err != nil || id == 0 {
				c.Error(apperr.ErrInvalidInput)
				return
			}
			uid, date = id, c.Query("date")
		}
		if uid == 0 {
			c.Error(apperr.ErrForbidden)
			return
		}
		ctx := c.Request.Context()
		if c.Request.Method == http.MethodPut {
			var in *Input
			d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
			d.DisallowUnknownFields()
			if d.Decode(&in) != nil || in == nil || d.Decode(new(any)) != io.EOF {
				c.Error(apperr.ErrInvalidInput)
				return
			}
			if err := s.Save(ctx, uid, date, *in); err != nil {
				c.Error(err)
				return
			}
		}
		v, err := s.Read(ctx, uid, date)
		if err != nil {
			c.Error(err)
			return
		}
		if internal {
			// Keep the manual answers, equipment IDs and profile out of this contract.
			response.OK(c, gin.H{"date": v.Date, "as_of": v.AsOf, "facts_version": v.Version, "decision": v.Decision,
				"trend": v.Trend, "day": brief(v.Day), "recent": brief(v.Recent), "previous": brief(v.Previous)})
			return
		}
		response.OK(c, v)
	}
}

func brief(w Window) gin.H {
	return gin.H{"from": w.From, "to": w.To, "food_days": w.Food.Days, "complete_days": w.Food.CompleteDays,
		"kcal_min": w.Food.KcalMin, "kcal_max": w.Food.KcalMax, "training_days": w.Training.Days, "sessions": w.Training.Sessions,
		"planned_sets": w.Training.Planned, "effective_sets": w.Training.Effective, "completion_pct": w.Training.Completion,
		"avg_rpe": w.Training.AvgRPE, "usable_reports": w.Pose.Usable, "degraded_reports": w.Pose.Degraded, "survey_days": w.Survey.Days}
}
