package workout

import (
	"database/sql"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"lefit/backend/internal/common/response"
	"lefit/backend/internal/daily"
)

// RegisterChatFacts belongs exclusively to the authenticated internal engine.
// No proposal keys, free-text notes, files or raw survey answers leave Go.
func RegisterChatFacts(r gin.IRouter, s *Service) {
	r.GET("/internal/v1/users/:id/chat-facts", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		uid, err := strconv.ParseUint(c.Param("id"), 10, 64)
		q := c.Request.URL.Query()
		for k, values := range q {
			if !slices.Contains([]string{"from", "to", "pose", "plan", "food", "training"}, k) || len(values) != 1 {
				c.Error(invalid)
				return
			}
		}
		now := s.clock()
		today := now.Format(time.DateOnly)
		from, to, pose := q.Get("from"), q.Get("to"), q.Get("pose")
		start, e1 := time.Parse(time.DateOnly, from)
		end, e2 := time.Parse(time.DateOnly, to)
		plan, food, training := q.Get("plan") == "1", q.Get("food") == "1", q.Get("training") == "1"
		if err != nil || uid == 0 || e1 != nil || e2 != nil || from < "1000-01-14" || end.Before(start) || end.Sub(start) > 30*24*time.Hour || to > today ||
			!slices.Contains([]string{"", "latest", "squat", "pushup", "plank"}, pose) || (!plan && !food && !training && pose == "") {
			c.Error(invalid)
			return
		}
		for _, k := range []string{"plan", "food", "training"} {
			if q.Has(k) && q.Get(k) != "1" {
				c.Error(invalid)
				return
			}
		}
		out := gin.H{"from": from, "to": to, "today": today}
		err = s.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			var d daily.View
			var err error
			if plan {
				d, err = daily.Snapshot(tx, uid, today, now)
				if err != nil {
					return err
				}
				v, err := s.chatPlan(tx, uid, now, d)
				if err != nil {
					return err
				}
				out["plan"] = v
			}
			if food || training {
				var w daily.Window
				switch {
				case plan && from == d.Recent.From && to == d.Date:
					w = d.Recent
				case plan && from == d.Date && to == d.Date:
					w = d.Day
				default:
					w, _, err = daily.MemoryWindow(tx, uid, from, to)
					if err != nil {
						return err
					}
				}
				if food {
					out["food"] = gin.H{"days": w.Food.Days, "complete_days": w.Food.CompleteDays, "entries": w.Food.Entries, "kcal_min": w.Food.KcalMin, "kcal_max": w.Food.KcalMax, "protein_g": w.Food.Protein, "carbs_g": w.Food.Carbs, "fat_g": w.Food.Fat}
				}
				if training {
					out["training"] = gin.H{"sessions": w.Training.Sessions, "effective_sets": w.Training.Effective, "days": w.Training.Days}
				}
			}
			if pose != "" {
				summary, err := lastPose(tx, uid, pose)
				if err != nil {
					return err
				}
				out["pose"] = summary
			}
			return nil
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if err != nil {
			c.Error(err)
			return
		}
		response.OK(c, out)
	})
}

func lastPose(tx *gorm.DB, uid uint64, action string) (gin.H, error) {
	return poseFacts(tx, uid, action, 0)
}

func poseFacts(tx *gorm.DB, uid uint64, action string, id uint64) (gin.H, error) {
	var row struct {
		ID                  uint64
		Date, Action, Codes string
	}
	err := tx.Raw(`SELECT p.id,CAST(DATE(s.started_at) AS CHAR) date,s.action_type action,
 COALESCE((SELECT GROUP_CONCAT(DISTINCT i.code ORDER BY i.code) FROM pose_issue_events i WHERE i.session_id=s.id),'') codes
 FROM pose_sessions s JOIN pose_reports p ON p.session_id=s.id
 WHERE s.user_id=? AND (?=0 OR p.id=?) AND (?='latest' OR s.action_type=?) AND s.status='finished'
 AND s.data_status='complete' AND p.data_status='complete' AND s.quality_score IS NOT NULL
 ORDER BY s.started_at DESC,s.id DESC LIMIT 1`, uid, id, id, action, action).Scan(&row).Error
	if err != nil || row.ID == 0 {
		return nil, err
	}
	labels := []string{}
	for _, code := range strings.Split(row.Codes, ",") {
		if name := daily.IssueLabel(code); name != "" {
			labels = append(labels, name)
		}
	}
	return gin.H{"report_id": row.ID, "action": row.Action, "date": row.Date, "issues": labels}, nil
}

func (s *Service) chatPlan(tx *gorm.DB, uid uint64, now time.Time, d daily.View) (gin.H, error) {
	var v Calendar
	if err := s.readCalendar(tx, uid, now, &v); err != nil {
		return nil, err
	}
	if v.Cycle != nil {
		if err := v.adviseSnapshot(tx, uid, now, d); err != nil {
			return nil, err
		}
	}
	available := d.Survey.Equipment
	if available == nil {
		available = d.Profile.Equipment
	}
	names := []string{}
	if len(available) > 0 {
		if err := tx.Table("equipment").Where("status='published' AND category_id IN ?", available).Order("id").Limit(20).Pluck("name", &names).Error; err != nil {
			return nil, err
		}
	}
	info := gin.H{"active": v.Cycle != nil, "state": d.Decision.State, "paused": v.Paused || d.Decision.State == "pause",
		"equipment": names, "equipment_confirmed": d.Survey.Equipment != nil, "minutes": d.Survey.Minutes, "pending": false}
	if v.Cycle == nil {
		return info, nil
	}
	info["planned_minutes"] = v.Cycle.Minutes
	for _, slot := range v.Slots {
		if slot.Scheduled != d.Date || slot.State != "pending" {
			continue
		}
		info["pending"] = true
		info["version"] = slot.Version
		var changes []gin.H
		if p, ok := v.Advice[slot.ID]; ok {
			for i, b := range p.Before.Targets {
				a := p.After.Targets[i]
				if b.Name != a.Name || b.Sets != a.Sets {
					changes = append(changes, gin.H{"before": b.Name, "after": a.Name, "sets": b.Sets, "new_sets": a.Sets})
				}
			}
		}
		info["changes"] = changes
	}
	return info, nil
}
