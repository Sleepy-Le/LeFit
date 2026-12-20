package memory

import (
	"encoding/json"
	"io"
	"lefit/backend/internal/privacy"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/terms"
)

func decode(c *gin.Context, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	d.DisallowUnknownFields()
	return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
}

func (s *Service) Register(r gin.IRouter) {
	g := r.Group("/memories", middleware.RequireRole("USER"))
	g.GET("", s.handle)
	g.POST("", s.handle)
}
func (s *Service) handle(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	uid := c.GetUint64(middleware.ContextUserIDKey)
	if uid == 0 {
		c.Error(apperr.ErrForbidden)
		return
	}
	ctx := c.Request.Context()
	if c.Request.Method == "POST" {
		var cmd Command
		if !decode(c, &cmd) {
			c.Error(apperr.ErrInvalidInput)
			return
		}
		if privacy.Bound(ctx) {
			if cmd.Action == "clear" {
				c.Error(apperr.ErrForbidden)
				return
			}
			if cmd.Action == "enable" {
				c.Error(privacy.Denied)
				return
			}
			if cmd.Action == "disable" {
				if err := privacy.DisableMemory(s.db.WithContext(ctx), uid, cmd.Consent); err != nil {
					c.Error(err)
					return
				}
				page, err := s.read(ctx, uid)
				if err != nil {
					c.Error(err)
					return
				}
				response.OK(c, page)
				return
			}
			if cmd.Action != "clear" && cmd.Action != "delete" && !privacy.Allowed(ctx, "health", "ai", "memory") {
				c.Error(privacy.Denied)
				return
			}
		}
		if c.GetBool(terms.RightsOnly) && cmd.Action != "disable" && cmd.Action != "clear" && cmd.Action != "delete" {
			c.Error(apperr.ErrTermsChanged)
			return
		}
		if s.limits != nil && cmd.Action != "disable" && cmd.Action != "clear" && cmd.Action != "delete" {
			a, err := s.writes.Take(ctx, s.limits, uid)
			if err != nil {
				c.Error(apperr.ErrNotReady)
				return
			}
			if a.Blocked != "" {
				c.Error(apperr.ErrResourceLimit.WithRetryAfter(a.RetryAfter))
				return
			}
			defer a.Release()
		}
		if err := s.change(ctx, uid, cmd); err != nil {
			c.Error(err)
			return
		}
	}
	page, err := s.read(ctx, uid)
	if err != nil {
		c.Error(err)
		return
	}
	response.OK(c, page)
}

type ref struct {
	ID      uint64 `json:"id"`
	Consent uint64 `json:"consent"`
	Version uint64 `json:"version"`
}
type lookup struct {
	Mode string `json:"mode"`
	Refs []ref  `json:"refs"`
}

// The manifest never carries text. Only a current job or verified top hits
// may fetch content, in the same SQL snapshot as the consent check.
func (s *Service) RegisterInternal(r gin.IRouter) {
	r.POST("/internal/v1/users/:id/memories", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		uid, err := strconv.ParseUint(c.Param("id"), 10, 64)
		var in lookup
		if err != nil || uid == 0 || !decode(c, &in) {
			c.Error(apperr.ErrInvalidInput)
			return
		}
		q := s.db.WithContext(c.Request.Context()).Table("memories m").
			Joins("JOIN memory_settings s ON s.user_id=m.user_id AND s.enabled=1 AND s.consent=m.consent").
			Joins("JOIN users u ON u.id=m.user_id AND u.status=1").
			Where("m.user_id=? AND m.deleted=0 AND m.dirty=0 AND m.content<>''", uid)
		switch in.Mode {
		case "manifest":
			if len(in.Refs) != 0 {
				c.Error(apperr.ErrInvalidInput)
				return
			}
			var refs = []ref{}
			err = q.Select("m.id,m.consent,m.version").Where("m.state='ready'").Limit(200).Scan(&refs).Error
			if err != nil {
				c.Error(err)
				return
			}
			response.OK(c, gin.H{"items": refs})
			return
		case "index", "verify":
			if len(in.Refs) < 1 || len(in.Refs) > 5 || in.Mode == "index" && len(in.Refs) != 1 {
				c.Error(apperr.ErrInvalidInput)
				return
			}
			state := "ready"
			if in.Mode == "index" {
				state = "running"
			}
			keys := [][]any{}
			for _, k := range in.Refs {
				keys = append(keys, []any{k.ID, k.Consent, k.Version})
			}
			items := []Item{}
			err = q.Select("m.id,m.consent,m.version,m.source,m.source_id,m.date_from,m.date_to,m.content").
				Where("m.state=? AND (m.id,m.consent,m.version) IN ?", state, keys).Scan(&items).Error
			if err != nil {
				c.Error(err)
				return
			}
			response.OK(c, gin.H{"items": items})
		default:
			c.Error(apperr.ErrInvalidInput)
		}
	})
}
