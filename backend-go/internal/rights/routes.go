// Package rights keeps owner decisions and cleanup initiation in MySQL.
package rights

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"lefit/backend/internal/auth/password"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/platform/ratelimit"
)

type Service struct {
	DB          *gorm.DB
	Redis       *redis.Client
	Namespace   string
	ClearCookie func(*gin.Context)
	Purge       func(context.Context, uint64, []string) error
	Sweep       func(context.Context, string, uint64) error
}

var conflict = &apperr.Error{Code: 1020, Key: "RIGHTS_CONFLICT", HTTPStatus: 409, Message: "重复提交、下载已失效或进度已变化，请刷新核对"}
var review = &apperr.Error{Code: 1021, Key: "RIGHTS_REVIEW", HTTPStatus: 409, Message: "存在需要人工核对的关联，尚未注销，请提交隐私申请"}

func uid(c *gin.Context) uint64 { return c.GetUint64(middleware.ContextUserIDKey) }
func decode(c *gin.Context, v any) error {
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return apperr.ErrInvalidInput
	}
	return nil
}
func (s *Service) handle(fn func(*gin.Context, *gorm.DB) (any, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		data, err := fn(c, s.DB.WithContext(c.Request.Context()))
		if err != nil {
			c.Error(err)
			return
		}
		if !c.Writer.Written() {
			response.OK(c, data)
		}
	}
}
func (s *Service) Register(r, admin *gin.RouterGroup, limit *ratelimit.Limiter) {
	throttle := func(scope string, n int) gin.HandlerFunc {
		return middleware.RateLimit(limit, middleware.RateLimitOptions{Scope: "rights:" + scope, Limit: n, Window: 10 * time.Minute, KeyFunc: middleware.RateLimitUserKey, Error: apperr.ErrResourceLimit})
	}
	me := r.Group("/rights", middleware.RequireRole("USER"))
	me.GET("", s.handle(inbox))
	me.POST("/tickets", throttle("ticket", 5), s.handle(ticket))
	me.POST("/actions", throttle("verify", 5), s.handle(s.action))
	me.POST("/download", throttle("download", 5), s.handle(download))
	me.DELETE("/export", s.handle(func(c *gin.Context, db *gorm.DB) (any, error) {
		return true, db.Exec("DELETE FROM rights_exports WHERE user_id=?", uid(c)).Error
	}))
	a := admin.Group("/rights", middleware.RequireRole("ADMIN"), throttle("staff", 100))
	a.GET("", s.handle(queue))
	a.POST("/lookup", s.handle(lookup))
	a.POST("/:id", s.handle(process))
}

type Ticket struct {
	ID        uint64    `json:"id"`
	Kind      string    `json:"kind"`
	Body      string    `json:"body"`
	State     string    `json:"state"`
	Reply     string    `json:"reply"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func inbox(c *gin.Context, db *gorm.DB) (any, error) {
	var rows []Ticket
	var grant struct {
		Receipt   string    `json:"receipt"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := db.Table("rights_tickets").Where("user_id=?", uid(c)).Order("id DESC").Limit(100).Find(&rows).Error; err != nil {
		return nil, err
	}
	err := db.Raw("SELECT receipt,expires_at FROM rights_exports WHERE user_id=? AND expires_at>NOW(3)", uid(c)).Scan(&grant).Error
	return gin.H{"tickets": rows, "grant": grant}, err
}
func valid(s string) bool { return s != "" && utf8.RuneCountInString(s) <= 1000 }
func ticket(c *gin.Context, db *gorm.DB) (any, error) {
	var req struct{ Kind, Body string }
	if decode(c, &req) != nil {
		return nil, apperr.ErrInvalidInput
	}
	req.Body = strings.TrimSpace(req.Body)
	if !valid(req.Body) || !map[string]bool{"complaint": true, "report": true, "appeal": true, "privacy": true}[req.Kind] {
		return nil, apperr.ErrInvalidInput
	}
	var result Ticket
	err := db.Transaction(func(tx *gorm.DB) error {
		if _, err := owner(tx, uid(c)); err != nil {
			return err
		}
		var n int64
		if err := tx.Table("rights_tickets").Where("user_id=? AND kind=? AND body=? AND (state!='answered' OR updated_at>DATE_SUB(NOW(),INTERVAL 1 DAY))", uid(c), req.Kind, req.Body).Count(&n).Error; err != nil {
			return err
		}
		if n != 0 {
			return conflict
		}
		if err := tx.Exec("INSERT INTO rights_tickets(user_id,kind,body) VALUES(?,?,?)", uid(c), req.Kind, req.Body).Error; err != nil {
			return err
		}
		return tx.Raw("SELECT * FROM rights_tickets WHERE id=LAST_INSERT_ID()").Scan(&result).Error
	})
	return result, err
}
func owner(tx *gorm.DB, id uint64) (string, error) {
	var hash string
	err := tx.Raw(`SELECT password_hash FROM users WHERE id=? AND status=1
 AND (SELECT GROUP_CONCAT(r.code) FROM user_roles ur JOIN roles r ON ur.role_id=r.id WHERE ur.user_id=users.id)='USER' FOR UPDATE`, id).Scan(&hash).Error
	if err == nil && hash == "" {
		err = apperr.ErrForbidden
	}
	return hash, err
}
func (s *Service) action(c *gin.Context, db *gorm.DB) (any, error) {
	var req struct {
		Action, Password, Confirm string
		ID                        uint64
	}
	if decode(c, &req) != nil || req.Action == "" || req.Confirm != req.Action || len(req.Password) > 72 {
		return nil, apperr.ErrInvalidInput
	}
	id := uid(c)
	c.Set("rights_operation", req.Action)
	receipt := uuid.NewString()
	err := db.Transaction(func(tx *gorm.DB) error {
		hash, err := owner(tx, id)
		if err != nil {
			return err
		}
		if !password.Verify(hash, req.Password) {
			return apperr.ErrInvalidCredentials
		}
		switch req.Action {
		case "export":
			return tx.Exec(`INSERT INTO rights_exports VALUES(?,?,DATE_ADD(NOW(3),INTERVAL 10 MINUTE))
 ON DUPLICATE KEY UPDATE receipt=?,expires_at=DATE_ADD(NOW(3),INTERVAL 10 MINUTE)`, id, receipt, receipt).Error
		case "clear":
			if err := tx.Exec("UPDATE memory_settings SET consent=consent+1 WHERE user_id=?", id).Error; err != nil {
				return err
			}
			return tx.Exec(`UPDATE memories m JOIN memory_settings s ON m.user_id=s.user_id
 SET m.deleted=1,m.dirty=0,m.content='',m.cycle_versions='',m.consent=s.consent,m.version=m.version+1,m.state='pending',m.attempts=0,m.due=NOW(3)
 WHERE m.user_id=? AND m.deleted=0`, id).Error
		case "close":
			if req.ID != 0 {
				return apperr.ErrInvalidInput
			}
			return s.close(tx, id, receipt)
		case "metric", "condition":
			table := "user_body_metrics"
			if req.Action == "condition" {
				table = "user_conditions"
			}
			return changed(tx.Exec("DELETE FROM "+table+" WHERE user_id=? AND id=?", id, req.ID))
		case "journal":
			var day string
			if err := tx.Raw("SELECT DATE_FORMAT(journal_date,'%Y-%m-%d') FROM journal_pages WHERE user_id=? AND id=? FOR UPDATE", id, req.ID).Scan(&day).Error; err != nil {
				return err
			}
			if day == "" {
				return conflict
			}
			if err := tx.Exec("DELETE FROM journal_polishes WHERE user_id=? AND journal_date=?", id, day).Error; err != nil {
				return err
			}
			return changed(tx.Exec("DELETE FROM journal_pages WHERE user_id=? AND id=?", id, req.ID))
		default:
			return apperr.ErrInvalidInput
		}
	})
	if err == nil && req.Action == "close" {
		c.Header("Clear-Site-Data", `"cache"`)
		s.ClearCookie(c)
	}
	return gin.H{"receipt": receipt}, err
}
func changed(r *gorm.DB) error {
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return conflict
	}
	return nil
}
func audit(tx *gorm.DB, actor, id uint64, action string) error {
	return tx.Exec("INSERT INTO admin_audit_logs(actor_user_id,action,target_type,target_id,result) VALUES(?,?,'rights',?,'success')", actor, "rights."+action, id).Error
}
func queue(c *gin.Context, db *gorm.DB) (any, error) {
	var rows []Ticket
	var jobs []Job
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := audit(tx, uid(c), 0, "read"); err != nil {
			return err
		}
		if err := tx.Table("rights_tickets").Where("state!='answered'").Order("id").Limit(100).Find(&rows).Error; err != nil {
			return err
		}
		return tx.Table("rights_jobs").Select("id,receipt,stage,attempts,due,last_error,rescan_at").Where("stage!='reviewed'").Order("due").Limit(100).Find(&jobs).Error
	})
	return gin.H{"tickets": rows, "jobs": jobs}, err
}
func lookup(c *gin.Context, db *gorm.DB) (any, error) {
	var req struct{ Receipt string }
	if decode(c, &req) != nil || len(req.Receipt) != 36 {
		return nil, apperr.ErrInvalidInput
	}
	var job Job
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw("SELECT id,stage FROM rights_jobs WHERE receipt=?", req.Receipt).Scan(&job).Error; err != nil {
			return err
		}
		return audit(tx, uid(c), job.ID, "lookup")
	})
	if err == nil && job.ID == 0 {
		return nil, apperr.ErrNotFound
	}
	return gin.H{"stage": job.Stage}, err
}

func process(c *gin.Context, db *gorm.DB) (any, error) {
	var req struct{ Action, Reply string }
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 || decode(c, &req) != nil {
		return nil, apperr.ErrInvalidInput
	}
	return true, db.Transaction(func(tx *gorm.DB) error {
		var r *gorm.DB
		switch req.Action {
		case "accept":
			r = tx.Exec("UPDATE rights_tickets SET state='processing' WHERE id=? AND state='received'", id)
		case "answer":
			req.Reply = strings.TrimSpace(req.Reply)
			if !valid(req.Reply) {
				return apperr.ErrInvalidInput
			}
			r = tx.Exec("UPDATE rights_tickets SET state='answered',reply=? WHERE id=? AND state='processing'", req.Reply, id)
		case "retry":
			r = tx.Exec("UPDATE rights_jobs SET due=NOW(3),last_error='' WHERE id=? AND last_error<>''", id)
		case "review":
			r = tx.Exec("UPDATE rights_jobs SET stage='reviewed' WHERE id=? AND stage='review'", id)
		default:
			return apperr.ErrInvalidInput
		}
		if err := changed(r); err != nil {
			return err
		}
		return audit(tx, uid(c), id, req.Action)
	})
}
