package memory

import (
	"context"
	"fmt"
	"lefit/backend/internal/safety"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/daily"
	"lefit/backend/internal/platform/ratelimit"
)

var zone = time.FixedZone("Asia/Shanghai", 8*3600)
var conflict = &apperr.Error{Code: 2051, Key: "MEMORY_CONFLICT", Message: "记忆或授权已变化，请重新加载后核对", HTTPStatus: 409}
var full = &apperr.Error{Code: 2052, Key: "MEMORY_FULL", Message: "已保存 200 条，请先删除不再需要的记忆", HTTPStatus: 409}

type indexer interface {
	SyncMemory(context.Context, ai.MemoryJob) error
}

func (s *Service) WithPrivacy() *Service { s.authorize = true; return s }

type Service struct {
	authorize     bool
	db            *gorm.DB
	client        indexer
	limits        *ratelimit.Limiter
	writes, index ratelimit.Resource
}
type redacted struct{ logger.Interface }

func (redacted) ParamsFilter(_ context.Context, q string, _ ...interface{}) (string, []interface{}) {
	return q, nil
}
func New(db *gorm.DB, c indexer) *Service {
	return &Service{db: db.Session(&gorm.Session{Logger: redacted{db.Logger}}), client: c}
}

func (s *Service) WithLimits(l *ratelimit.Limiter, n, multiplier int) *Service {
	s.limits = l
	s.writes = ratelimit.Resource{Scope: "memory-write", User: n, Global: n * multiplier, Window: time.Minute}
	s.index = ratelimit.Resource{Scope: "memory-index", User: n, Global: n * multiplier, Window: time.Minute, ActiveUser: 1, ActiveGlobal: 2, Timeout: 60 * time.Second}
	return s
}

type Settings struct {
	Enabled bool   `json:"enabled"`
	Consent uint64 `json:"consent"`
}
type Item struct {
	ID            uint64 `json:"id"`
	UserID        uint64 `json:"-"`
	Consent       uint64 `json:"consent"`
	Source        string `json:"source"`
	SourceID      string `json:"source_id"`
	DateFrom      string `json:"date_from"`
	DateTo        string `json:"date_to"`
	Content       string `json:"content,omitempty"`
	CycleVersions string `json:"cycle_versions,omitempty"`
	Version       uint64 `json:"version"`
	Deleted       bool   `json:"-"`
	Dirty         bool   `json:"dirty"`
	State         string `json:"state"`
	Attempts      int    `json:"attempts"`
}

func (Item) TableName() string { return "memories" }

type Page struct {
	Settings `gorm:"embedded"`
	Today    string `json:"today"`
	Items    []Item `json:"items" gorm:"-"`
	Cleaning int64  `json:"cleaning"`
}
type Command struct {
	Action  string  `json:"action"`
	Consent *uint64 `json:"consent"`
	ID      uint64  `json:"id"`
	Version uint64  `json:"version"`
	Source  string  `json:"source"`
	Date    string  `json:"date"`
	Text    string  `json:"text"`
	Token   string  `json:"token"`
}

func (s *Service) read(ctx context.Context, uid uint64) (Page, error) {
	p := Page{Today: time.Now().In(zone).Format(time.DateOnly), Items: []Item{}}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("memory_settings").Where("user_id=?", uid).Find(&p.Settings).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id=? AND deleted=0", uid).Order("date_to DESC,id DESC").Find(&p.Items).Error; err != nil {
			return err
		}
		return tx.Model(&Item{}).Where("user_id=? AND deleted=1 AND state<>'clean'", uid).Count(&p.Cleaning).Error
	})
	return p, err
}

const reset = "version=version+1,state='pending',attempts=0,due=NOW(3)"
const erase = "deleted=1,dirty=0,content='',cycle_versions=''," + reset

func (s *Service) change(ctx context.Context, uid uint64, c Command) error {
	if c.Consent == nil {
		return apperr.ErrInvalidInput
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var id uint64
		if err := tx.Raw("SELECT id FROM users WHERE id=? AND status=1 FOR UPDATE", uid).Scan(&id).Error; err != nil {
			return err
		}
		if id == 0 {
			return apperr.ErrForbidden
		}
		var cfg Settings
		if err := tx.Raw("SELECT enabled,consent FROM memory_settings WHERE user_id=? FOR UPDATE", uid).Scan(&cfg).Error; err != nil {
			return err
		}
		if cfg.Consent != *c.Consent {
			return conflict
		}
		if (c.Action == "save" || c.Action == "edit") && safety.Decision(c.Text) != "" {
			return apperr.ErrInvalidInput
		}
		switch c.Action {
		case "enable", "disable", "clear":
			if c.ID != 0 || c.Version != 0 || c.Source != "" || c.Date != "" || c.Text != "" || c.Token != "" {
				return apperr.ErrInvalidInput
			}
			enabled := c.Action == "enable"
			if c.Action == "clear" {
				enabled = cfg.Enabled
			} else if enabled == cfg.Enabled {
				return conflict
			}
			next := cfg.Consent + 1
			if err := tx.Exec(`INSERT INTO memory_settings(user_id,enabled,consent) VALUES(?,?,?)
 ON DUPLICATE KEY UPDATE enabled=VALUES(enabled),consent=VALUES(consent)`, uid, enabled, next).Error; err != nil {
				return err
			}
			if c.Action == "clear" {
				return tx.Exec("UPDATE memories SET consent=?,"+erase+" WHERE user_id=? AND deleted=0", next, uid).Error
			}
			return tx.Exec("UPDATE memories SET consent=?,"+reset+" WHERE user_id=? AND deleted=0", next, uid).Error
		case "save":
			if !cfg.Enabled {
				return conflict
			}
			return create(tx, uid, cfg.Consent, c)
		case "delete", "edit", "rebuild":
			if c.ID == 0 || c.Version == 0 || c.Source != "" || c.Token != "" || c.Date != "" || c.Action != "edit" && c.Text != "" {
				return apperr.ErrInvalidInput
			}
			var m Item
			if err := tx.Raw("SELECT * FROM memories WHERE user_id=? AND id=? AND deleted=0 FOR UPDATE", uid, c.ID).Scan(&m).Error; err != nil {
				return err
			}
			if m.ID == 0 {
				return apperr.ErrNotFound
			}
			if c.Version != m.Version {
				return conflict
			}
			if c.Action == "delete" {
				return tx.Exec("UPDATE memories SET "+erase+" WHERE id=? AND user_id=?", m.ID, uid).Error
			}
			if !cfg.Enabled {
				return conflict
			}
			if c.Action == "edit" {
				if !m.manual() || !validText(c.Text) {
					return apperr.ErrInvalidInput
				}
				return tx.Exec("UPDATE memories SET content=?,"+reset+" WHERE id=? AND user_id=?", strings.TrimSpace(c.Text), m.ID, uid).Error
			}
			return tx.Exec("UPDATE memories SET dirty=?,"+reset+" WHERE id=? AND user_id=?", !m.manual(), m.ID, uid).Error
		default:
			return apperr.ErrInvalidInput
		}
	})
}

func (m Item) manual() bool { return m.Source == "preference" || m.Source == "feedback" }
func validText(v string) bool {
	return strings.TrimSpace(v) != "" && utf8.RuneCountInString(v) <= 120 && !strings.Contains(strings.ToLower(v), "://") && !strings.ContainsAny(v, "<>") && strings.IndexFunc(v, unicode.IsControl) < 0
}

func create(tx *gorm.DB, uid, consent uint64, c Command) error {
	d, err := time.ParseInLocation(time.DateOnly, c.Date, zone)
	if err != nil || c.Date < "1000-01-14" || c.Date > time.Now().In(zone).Format(time.DateOnly) || c.ID != 0 || c.Version != 0 {
		return apperr.ErrInvalidInput
	}
	m := Item{UserID: uid, Consent: consent, Source: c.Source, DateFrom: c.Date, DateTo: c.Date, Version: 1, State: "pending"}
	if m.manual() {
		if uuid.Validate(c.Token) != nil || len(c.Token) != 36 || !validText(c.Text) {
			return apperr.ErrInvalidInput
		}
		m.SourceID = strings.ToLower(c.Token)
		m.Content = strings.TrimSpace(c.Text)
	} else {
		if (c.Source != "day" && c.Source != "week") || c.Text != "" || c.Token != "" {
			return apperr.ErrInvalidInput
		}
		m.SourceID = c.Date
		if c.Source == "week" {
			m.DateFrom = d.AddDate(0, 0, -6).Format(time.DateOnly)
		}
		if err := summarize(tx, &m); err != nil {
			return err
		}
		if m.Content == "" {
			return &apperr.Error{Code: 2053, Key: "MEMORY_EMPTY", Message: "这段时间暂无可保存的训练、饮食、姿态或时间反馈", HTTPStatus: 400}
		}
	}
	// change already locks this user's settings, serializing creation, deletion and
	// edits. Locking a missing unique key here would gap-lock other users' inserts.
	var old Item
	if err := tx.Raw("SELECT * FROM memories WHERE user_id=? AND source=? AND source_id=?", uid, m.Source, m.SourceID).Scan(&old).Error; err != nil {
		return err
	}
	if old.ID != 0 && !old.Deleted {
		if m.manual() && (m.Content != old.Content || m.DateTo != old.DateTo) {
			return conflict
		}
		return nil
	}
	var n int64
	if err := tx.Model(&Item{}).Where("user_id=? AND deleted=0", uid).Count(&n).Error; err != nil {
		return err
	}
	if n >= 200 {
		return full
	}
	if old.ID != 0 {
		if m.manual() {
			return conflict
		}
		return tx.Exec("UPDATE memories SET deleted=0,dirty=0,consent=?,content=?,cycle_versions=?,"+reset+" WHERE user_id=? AND id=?", consent, m.Content, m.CycleVersions, uid, old.ID).Error
	}
	return tx.Create(&m).Error
}

var cycle = regexp.MustCompile("^cycle:[0-9]+/slot:[0-9]+/v[0-9]+$")

func summarize(tx *gorm.DB, m *Item) error {
	w, zero, err := daily.MemoryWindow(tx, m.UserID, m.DateFrom, m.DateTo)
	if err != nil {
		return err
	}
	var parts []string
	m.CycleVersions = ""
	if t := w.Training; t.Sessions > 0 {
		parts = append(parts, fmt.Sprintf("完成训练%d场，有效%d组", t.Sessions, t.Effective))
		var versions []string
		if err := tx.Raw(`SELECT plan_version FROM workouts WHERE user_id=? AND status='finished' AND training_date BETWEEN ? AND ? AND plan_version LIKE 'cycle:%' ORDER BY id DESC LIMIT 6`, m.UserID, m.DateFrom, m.DateTo).Scan(&versions).Error; err != nil {
			return err
		}
		for _, v := range versions {
			if !cycle.MatchString(v) {
				return apperr.ErrInternal
			}
		}
		m.CycleVersions = strings.Join(versions, ", ")
	}
	if f := w.Food; f.Days > 0 {
		parts = append(parts, fmt.Sprintf("饮食有记录%d天，其中本人确认完整%d天", f.Days, f.CompleteDays))
	}
	if w.Pose.Usable > 0 {
		var labels []string
		for code := range w.Pose.Issues {
			if label := daily.IssueLabel(code); label != "" {
				labels = append(labels, label)
			}
		}
		sort.Strings(labels)
		p := fmt.Sprintf("完整姿态报告%d份", w.Pose.Usable)
		if len(labels) > 0 {
			p += "，动作提示含" + strings.Join(labels, "、")
		}
		parts = append(parts, p)
	}
	if zero > 0 {
		parts = append(parts, fmt.Sprintf("本人填报没空训练（可用时间为零）%d天", zero))
	}
	if w.Survey.AvgFatigue != nil {
		parts = append(parts, fmt.Sprintf("本人填报疲劳均值%.1f（%d天）", *w.Survey.AvgFatigue, w.Survey.FatigueDays))
	}
	m.Content = strings.Join(parts, "。")
	m.Dirty = false
	return nil
}
