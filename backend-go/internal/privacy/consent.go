// Package privacy binds personal processing to the owner's latest decision.
package privacy

import (
	"context"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"io"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/terms"
	"net/http"
	"time"
)

const Version = "2026-12-18.22"

var Denied = &apperr.Error{Code: 1018, Key: "PRIVACY_REQUIRED", HTTPStatus: 403, Message: "请在分项授权页查看并选择该用途"}
var Changed = &apperr.Error{Code: 1019, Key: "PRIVACY_CHANGED", HTTPStatus: 409, Message: "授权版本或状态已变化，请刷新后重新选择"}

type Event struct {
	ID        uint64    `json:"id"`
	Purpose   string    `json:"purpose"`
	Version   string    `json:"version"`
	Action    string    `json:"action"`
	DecidedAt time.Time `json:"decided_at"`
}
type State struct {
	Unavailable []string        `json:"unavailable,omitempty"`
	Version     string          `json:"version"`
	Revision    uint64          `json:"revision"`
	Allowed     map[string]bool `json:"allowed"`
	Since       time.Time       `json:"-"`
}
type Decision struct {
	Purpose  string  `json:"purpose"`
	Version  string  `json:"version"`
	Action   string  `json:"action"`
	Revision *uint64 `json:"revision"`
}

func Current(db *gorm.DB, uid uint64) (State, error) {
	s := State{Version: Version, Allowed: map[string]bool{"health": false, "ai": false, "photo": false, "vision": false, "memory": false}}
	var rows []Event
	err := db.Raw(`SELECT * FROM privacy_events WHERE id IN (SELECT MAX(id) FROM privacy_events WHERE user_id=? GROUP BY purpose)`, uid).Scan(&rows).Error
	for _, e := range rows {
		if e.ID > s.Revision {
			s.Revision = e.ID
			s.Since = e.DecidedAt
		}
		s.Allowed[e.Purpose] = e.Version == Version && e.Action == "grant"
	}
	for _, p := range []string{"ai", "photo", "vision", "memory"} {
		if !available(p) {
			s.Unavailable = append(s.Unavailable, p)
		}
	}
	return s, err
}
func record(tx *gorm.DB, uid uint64, purpose, action string) error {
	return tx.Exec("INSERT INTO privacy_events(user_id,purpose,version,action) VALUES(?,?,?,?)", uid, purpose, Version, action).Error
}

// Keep the existing memory counter and deletion semantics. Only supersede active leases.
func setMemory(tx *gorm.DB, uid uint64, on bool) error {
	if err := tx.Exec(`INSERT INTO memory_settings(user_id,enabled,consent) VALUES(?,?,1)
 ON DUPLICATE KEY UPDATE enabled=?,consent=consent+1`, uid, on, on).Error; err != nil {
		return err
	}
	return tx.Exec(`UPDATE memories m JOIN memory_settings s ON m.user_id=s.user_id
 SET m.consent=s.consent,m.version=m.version+1,m.state='pending',m.attempts=0,m.due=NOW(3)
 WHERE m.user_id=? AND m.deleted=0`, uid).Error
}
func Change(db *gorm.DB, uid uint64, d Decision) error {
	if d.Version != Version {
		return Changed
	}
	if d.Revision == nil || (d.Action != "grant" && d.Action != "deny" && d.Action != "withdraw") {
		return apperr.ErrInvalidInput
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var id uint64
		if err := tx.Raw("SELECT id FROM users WHERE id=? AND status=1 FOR UPDATE", uid).Scan(&id).Error; err != nil {
			return err
		}
		if id == 0 {
			return apperr.ErrForbidden
		}
		s, err := Current(tx, uid)
		if err != nil {
			return err
		}
		old, ok := s.Allowed[d.Purpose]
		if !ok {
			return apperr.ErrInvalidInput
		}
		var last Event
		if err = tx.Table("privacy_events").Where("user_id=? AND purpose=?", uid, d.Purpose).Order("id DESC").Limit(1).Find(&last).Error; err != nil {
			return err
		}
		if d.Action == "grant" && !available(d.Purpose) {
			return Denied
		}
		if last.Version == Version && last.Action == d.Action {
			return nil
		}
		if *d.Revision != s.Revision || d.Action == "deny" && old {
			return Changed
		}
		on := d.Action == "grant"

		if on && (d.Purpose == "memory" && !(s.Allowed["ai"] && s.Allowed["health"]) || d.Purpose == "vision" && !s.Allowed["photo"]) {
			return Denied
		}
		if err = record(tx, uid, d.Purpose, d.Action); err != nil {
			return err
		}
		if d.Purpose == "memory" {
			return setMemory(tx, uid, on)
		}
		if !on && d.Purpose == "photo" && s.Allowed["vision"] {
			return record(tx, uid, "vision", "withdraw")
		}
		if !on && (d.Purpose == "health" || d.Purpose == "ai") && s.Allowed["memory"] {
			if err = record(tx, uid, "memory", "withdraw"); err != nil {
				return err
			}
			return setMemory(tx, uid, false)
		}
		return nil
	})
}
func Register(r *gin.RouterGroup, db *gorm.DB, invalidate func(context.Context, uint64)) {
	handle := func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		uid := c.GetUint64(middleware.ContextUserIDKey)
		ctx := c.Request.Context()
		q := db.WithContext(ctx)
		if c.Request.Method == "POST" {
			var d Decision
			dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 2048))
			dec.DisallowUnknownFields()
			if dec.Decode(&d) != nil || dec.Decode(new(any)) != io.EOF {
				c.Error(apperr.ErrInvalidInput)
				return
			}
			if c.GetBool(terms.RightsOnly) && d.Action == "grant" {
				c.Error(apperr.ErrTermsChanged)
				return
			}
			if err := Change(q, uid, d); err != nil {
				c.Error(err)
				return
			}
			if invalidate != nil {
				invalidate(ctx, uid)
			}
		}
		s, err := Current(q, uid)
		if err != nil {
			c.Error(err)
			return
		}
		response.OK(c, s)
	}
	user := middleware.RequireRole("USER")
	r.GET("/privacy", user, handle)
	r.POST("/privacy", user, handle)
	r.GET("/privacy/history", user, func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		rows := []Event{}
		if err := db.WithContext(c.Request.Context()).Table("privacy_events").Where("user_id=?", c.GetUint64(middleware.ContextUserIDKey)).Order("id desc").Find(&rows).Error; err != nil {
			c.Error(err)
			return
		}
		response.OK(c, rows)
	})
	r.Use(Gate(db))
}
func DisableMemory(db *gorm.DB, uid uint64, consent *uint64) error {
	if consent == nil {
		return apperr.ErrInvalidInput
	}
	s, err := Current(db, uid)
	if err != nil {
		return err
	}
	var n uint64
	if err = db.Table("memory_settings").Select("consent").Where("user_id=?", uid).Scan(&n).Error; err != nil {
		return err
	}
	if n != *consent {
		return Changed
	}
	return Change(db, uid, Decision{"memory", Version, "withdraw", &s.Revision})
}
