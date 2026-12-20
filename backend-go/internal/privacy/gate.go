package privacy

import (
	"context"
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/middleware"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type key struct{}
type grant struct {
	State
	db  *gorm.DB
	uid uint64
}

func Bind(ctx context.Context, db *gorm.DB, uid uint64) (context.Context, error) {
	s, err := Current(db.WithContext(ctx), uid)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, key{}, grant{s, db, uid}), nil
}
func Bound(ctx context.Context) bool      { return ctx.Value(key{}) != nil }
func Since(ctx context.Context) time.Time { g, _ := ctx.Value(key{}).(grant); return g.Since }
func Copy(dst, src context.Context) context.Context {
	if g, ok := src.Value(key{}).(grant); ok {
		return context.WithValue(dst, key{}, g)
	}
	return dst
}
func Allowed(ctx context.Context, needs ...string) bool {
	g, ok := ctx.Value(key{}).(grant)
	if !ok {
		return false
	}
	for _, p := range needs {
		if !g.Allowed[p] || !available(p) {
			return false
		}
	}
	return true
}
func Token(ctx context.Context) string {
	g, ok := ctx.Value(key{}).(grant)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d.%d", g.uid, g.Revision)
}
func Check(ctx context.Context) error {
	g, ok := ctx.Value(key{}).(grant)
	if !ok {
		return Denied
	}
	var rev uint64
	var active bool
	err := g.db.WithContext(ctx).Raw("SELECT EXISTS(SELECT 1 FROM users WHERE id=? AND status=1),COALESCE(MAX(id),0) FROM privacy_events WHERE user_id=?", g.uid, g.uid).Row().Scan(&active, &rev)
	if err != nil {
		return err
	}
	if !active || rev != g.Revision {
		return Changed
	}
	return nil
}
func Gate(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := strings.TrimPrefix(c.FullPath(), "/api/v1/")
		part, _, _ := strings.Cut(path, "/")
		method := c.Request.Method
		if part == "admin" || method == "DELETE" || strings.HasPrefix(part, "equipment") {
			return
		}
		if c.GetString(middleware.ContextUserRoleKey) == "ADMIN" && part == "files" {
			return
		}
		uid := c.GetUint64(middleware.ContextUserIDKey)
		ctx, err := Bind(c.Request.Context(), db, uid)
		if err != nil {
			c.Abort()
			c.Error(err)
			return
		}
		c.Request = c.Request.WithContext(ctx)
		c.Header("Cache-Control", "private, no-store")
		var need []string
		switch part {
		case "profile", "daily-state", "workouts", "cycles", "training-plans", "pose":
			if path != "pose/rule-configs/current" {
				need = []string{"health"}
			}
		case "chat":
			if method != "GET" {
				need = []string{"ai", "health"}
			}
		case "exercises":
			if method == "POST" {
				need = []string{"health"}
			}
		case "files":
			if method != "GET" {
				need = []string{"photo"}
			}
		case "food":
			switch {
			case strings.HasPrefix(path, "food/recognitions"), path == "food/checkins" && method == "POST":
				need = []string{"photo", "vision"}
			case strings.HasPrefix(path, "food/stickers"):
				need = []string{"photo"}
			case strings.HasSuffix(path, "/polish"):
				need = []string{"ai"}
			}
		}
		if !Allowed(ctx, need...) {
			c.Abort()
			c.Error(Denied)
		}
	}
}

// Python returns the opaque revision on each data fetch and immediately before each provider request.
func Internal(r *gin.Engine, db *gorm.DB) {
	r.Use(func(c *gin.Context) {
		path := c.FullPath()
		personal := strings.HasPrefix(path, "/internal/v1/users/")
		image := strings.HasPrefix(path, "/internal/v1/images/")
		if !personal && !image && path != "/internal/v1/privacy/check" {
			return
		}
		token := c.GetHeader("X-Privacy")
		id, _, _ := strings.Cut(token, ".")
		uid, err := strconv.ParseUint(id, 10, 64)
		if err != nil || uid == 0 || personal && id != c.Param("id") {
			c.Abort()
			c.Error(Denied)
			return
		}
		ctx, err := Bind(c.Request.Context(), db, uid)
		var active int64
		if err == nil {
			err = db.WithContext(ctx).Table("users").Where("id=? AND status=1", uid).Count(&active).Error
		}
		if err != nil || active != 1 || Token(ctx) != token {
			c.Abort()
			c.Error(Changed)
			return
		}
		c.Request = c.Request.WithContext(ctx)
		var need []string
		switch {
		case image:
			var count int64
			err = db.WithContext(ctx).Table("files").Where("id=? AND owner_user_id=? AND deleted_at IS NULL", c.Param("file_id"), uid).Count(&count).Error
			if err != nil || count != 1 {
				c.Abort()
				c.Error(Denied)
				return
			}
			need = []string{"photo"}
			if c.GetHeader("X-Privacy-Use") != "sticker" {
				var purpose string
				if db.WithContext(ctx).Table("files").Select("purpose").Where("id=?", c.Param("file_id")).Scan(&purpose).Error != nil || (purpose != "chat_image" && purpose != "food_image") {
					c.Abort()
					c.Error(Denied)
					return
				}
				need = append(need, "vision")
			}
		case strings.HasSuffix(path, "/memories"):
			need = []string{"health", "ai", "memory"}
		case personal:
			need = []string{"health", "ai"}
		default:
			need = strings.Split(c.GetHeader("X-Privacy-Need"), ",")
		}
		if !Allowed(ctx, need...) {
			c.Abort()
			c.Error(Denied)
		}
	})
	r.GET("/internal/v1/privacy/check", func(c *gin.Context) { response.OK(c, true) })
}

func Attach(req *http.Request) error {
	ctx := req.Context()
	if !Bound(ctx) {
		return nil
	} // public knowledge, cleanup
	if err := Check(ctx); err != nil {
		return err
	}
	req.Header.Set("X-Privacy", Token(ctx))
	return nil
}

// Configured once before starting any HTTP server or worker. Only domestic
// processors covered by the published notice can be enabled in production.
var processors map[string]bool

func ConfigureProcessors(env, verified string) {
	if !strings.EqualFold(strings.TrimSpace(env), "prod") && !strings.EqualFold(strings.TrimSpace(env), "production") {
		return
	}
	processors = map[string]bool{"health": true}
	for _, p := range strings.Split(verified, ",") {
		switch strings.TrimSpace(p) {
		case "ai", "vision", "photo", "memory":
			processors[strings.TrimSpace(p)] = true
		}
	}
}
func available(p string) bool { return processors == nil || processors[p] }
