package workout

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"lefit/backend/internal/common/apperr"
)

var cycleConflict = &apperr.Error{Code: 2050, Key: "CYCLE_CONFLICT", Message: "周期、日期、状态或建议已变化，请刷新后核对", HTTPStatus: 409}

type Cycle struct {
	ID        uint64     `json:"id"`
	UserID    uint64     `json:"-"`
	PlanID    uint64     `json:"plan_id"`
	StartDate string     `json:"start_date"`
	EndDate   string     `json:"end_date"`
	Weekdays  []int      `json:"weekdays" gorm:"serializer:json"`
	Minutes   int        `json:"minutes"`
	EndedAt   *time.Time `json:"ended_at"`
}

func (Cycle) TableName() string { return "training_cycles" }

type Schedule struct {
	Scheduled string   `json:"scheduled"`
	State     string   `json:"state"`
	Targets   []Target `json:"targets" gorm:"serializer:json"`
}
type CycleSlot struct {
	ID       uint64 `json:"id"`
	CycleID  uint64 `json:"cycle_id"`
	WeekNo   int    `json:"week_no"`
	DayIndex int    `json:"day_index"`
	Focus    string `json:"focus"`
	Version  int    `json:"version"`
	Schedule
	WorkoutID     *uint64 `json:"workout_id"`
	WorkoutStatus string  `json:"workout_status" gorm:"->"`
}
type Proposal struct {
	Key          string   `json:"key"`
	Kind         string   `json:"kind"`
	InputVersion string   `json:"input_version"`
	RuleVersion  string   `json:"rule_version"`
	Date         string   `json:"date"`
	Expires      string   `json:"expires"`
	Before       Schedule `json:"before"`
	After        Schedule `json:"after"`
	Reasons      []string `json:"reasons"`
	Sources      []string `json:"sources"`
}
type CycleEvent struct {
	ID        uint64    `json:"id"`
	CycleID   uint64    `json:"cycle_id"`
	SlotID    *uint64   `json:"slot_id"`
	Action    string    `json:"action"`
	Version   int       `json:"version"`
	Proposal  *Proposal `json:"proposal" gorm:"serializer:json"`
	CreatedAt time.Time `json:"created_at"`
}
type CreateCycle struct {
	PlanID    uint64 `json:"plan_id"`
	StartDate string `json:"start_date"`
	Weekdays  []int  `json:"weekdays"`
}
type CycleCommand struct {
	CycleID uint64 `json:"cycle_id"`
	SlotID  uint64 `json:"slot_id"`
	Version int    `json:"version"`
	Action  string `json:"action"`
	Key     string `json:"key"`
	Date    string `json:"date"`
	EventID uint64 `json:"event_id"`
}
type Calendar struct {
	Today   string              `json:"today"`
	Cycle   *Cycle              `json:"cycle"`
	Slots   []CycleSlot         `json:"slots"`
	History []CycleEvent        `json:"history"`
	Advice  map[uint64]Proposal `json:"advice"`
	Review  *Review             `json:"review"`
	Notice  string              `json:"notice"`
	Paused  bool                `json:"paused"`
}

func registerCycles(r gin.IRouter, s *Service) {
	g := r.Group("/cycles")
	g.Use(func(c *gin.Context) { c.Header("Cache-Control", "private, no-store") })
	g.GET("", handle(func(c *gin.Context, uid, _ uint64) (any, error) {
		return s.calendar(c.Request.Context(), uid)
	}))
	g.POST("", handle(func(c *gin.Context, uid, _ uint64) (any, error) {
		var in CreateCycle
		if !decode(c, &in) {
			return nil, invalid
		}
		return s.createCycle(c.Request.Context(), uid, in)
	}))
	g.POST("/actions", handle(func(c *gin.Context, uid, _ uint64) (any, error) {
		var in CycleCommand
		if !decode(c, &in) {
			return nil, invalid
		}
		return s.cycleAction(c.Request.Context(), uid, in)
	}))
}

func lockOwner(tx *gorm.DB, uid uint64) error {
	var id uint64
	if err := tx.Raw("SELECT id FROM users WHERE id=? FOR UPDATE", uid).Scan(&id).Error; err != nil {
		return err
	}
	if id == 0 {
		return apperr.ErrForbidden
	}
	return nil
}
func plus(date string, n int) string {
	t, _ := time.ParseInLocation(time.DateOnly, date, shanghai)
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}

// Longer (8–14 day) splits rotate through the chosen days across weeks.
func fitsSchedule(days, weekdays, weeks int) bool {
	if days < 1 || days > 14 || weekdays < 1 || weekdays > 7 {
		return false
	}
	if days <= 7 {
		return days == weekdays
	}
	return weekdays*weeks >= days
}

func (s *Service) createCycle(ctx context.Context, uid uint64, in CreateCycle) (Cycle, error) {
	var out Cycle
	start, err := time.ParseInLocation(time.DateOnly, in.StartDate, shanghai)
	if err != nil || in.PlanID == 0 || len(in.Weekdays) < 1 || len(in.Weekdays) > 7 {
		return out, invalid
	}
	for i, d := range in.Weekdays {
		if d < 1 || d > 7 || slices.Contains(in.Weekdays[:i], d) {
			return out, invalid
		}
	}
	p, err := s.plans.Get(ctx, uid, in.PlanID)
	if err != nil {
		return out, err
	}
	type day struct {
		Index int    `json:"day_index"`
		Focus string `json:"focus"`
	}
	var template struct {
		Weeks int   `json:"cycle_weeks"`
		Days  []day `json:"days"`
	}
	if json.Unmarshal(p.PlanJSON, &template) != nil || p.Status != "adopted" || p.CycleWeeks < 1 || p.CycleWeeks > 52 || template.Weeks != p.CycleWeeks || !fitsSchedule(len(template.Days), len(in.Weekdays), p.CycleWeeks) {
		return out, invalid
	}
	slices.SortFunc(template.Days, func(a, b day) int { return a.Index - b.Index })
	end := plus(in.StartDate, p.CycleWeeks*7-1)
	if len(end) != 10 {
		return out, invalid
	}
	out = Cycle{UserID: uid, PlanID: p.ID, StartDate: in.StartDate, EndDate: end, Weekdays: in.Weekdays, Minutes: p.SessionDurationMin}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockOwner(tx, uid); err != nil {
			return err
		}
		now := s.clock()
		if in.StartDate < now.Format(time.DateOnly) {
			return invalid
		}
		var active int64
		if err := tx.Model(&Cycle{}).Where("active_owner=?", uid).Count(&active).Error; err != nil {
			return err
		}
		if active > 0 {
			return cycleConflict
		}
		if err := tx.Create(&out).Error; err != nil {
			return err
		}
		targetsByDay := map[int][]Target{}
		for _, d := range template.Days {
			if d.Index < 1 || d.Index > 14 {
				return invalid
			}
			var w Workout
			week := 1
			if err := fromPlan(p, tx, &w, Start{PlanID: &p.ID, CycleWeek: &week, DayIndex: &d.Index}); err != nil {
				return err
			}
			var targets []Target
			for _, m := range w.Moves {
				targets = append(targets, *m.Target)
			}
			targetsByDay[d.Index] = targets
		}
		var slots []CycleSlot
		for offset := 0; offset < 7*p.CycleWeeks; offset++ {
			date := start.AddDate(0, 0, offset)
			if !slices.Contains(in.Weekdays, (int(date.Weekday())+6)%7+1) {
				continue
			}
			d := template.Days[len(slots)%len(template.Days)]
			slots = append(slots, CycleSlot{
				CycleID: out.ID, WeekNo: offset/7 + 1, DayIndex: d.Index, Focus: d.Focus, Version: 1,
				Schedule: Schedule{Scheduled: date.Format(time.DateOnly), State: "pending", Targets: targetsByDay[d.Index]},
			})
		}
		if err := tx.CreateInBatches(slots, 20).Error; err != nil {
			return err
		}
		return tx.Create(&CycleEvent{CycleID: out.ID, Action: "create", CreatedAt: now}).Error
	})
	return out, err
}

func (s *Service) calendar(ctx context.Context, uid uint64) (Calendar, error) {
	var v Calendar
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return s.loadCalendar(tx, uid, s.clock(), &v)
	})
	return v, err
}
func (s *Service) loadCalendar(tx *gorm.DB, uid uint64, now time.Time, v *Calendar) error {
	if err := s.readCalendar(tx, uid, now, v); err != nil || v.Cycle == nil {
		return err
	}
	return v.advise(tx, uid, now)
}
func (s *Service) readCalendar(tx *gorm.DB, uid uint64, now time.Time, v *Calendar) error {
	*v = Calendar{Today: now.Format(time.DateOnly), Slots: []CycleSlot{}, History: []CycleEvent{}, Advice: map[uint64]Proposal{}}
	var c Cycle
	if err := tx.Where("active_owner=?", uid).Find(&c).Error; err != nil {
		return err
	}
	if err := tx.Model(&CycleEvent{}).Joins("JOIN training_cycles c ON c.id=cycle_events.cycle_id").Where("c.user_id=?", uid).Order("cycle_events.id DESC").Find(&v.History).Error; err != nil {
		return err
	}
	if c.ID == 0 {
		return nil
	}
	v.Cycle = &c
	if err := tx.Model(&CycleSlot{}).Select("cycle_slots.*,COALESCE(w.status,'') workout_status").Joins("LEFT JOIN workouts w ON w.id=cycle_slots.workout_id AND w.user_id=?", uid).Where("cycle_id=?", c.ID).Order("scheduled").Find(&v.Slots).Error; err != nil {
		return err
	}
	return nil
}

func (s *Service) cycleAction(ctx context.Context, uid uint64, in CycleCommand) (CycleSlot, error) {
	var slot CycleSlot
	if in.CycleID == 0 || in.Action == "" {
		return slot, invalid
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockOwner(tx, uid); err != nil {
			return err
		}
		now := s.clock()
		var v Calendar
		if err := s.loadCalendar(tx, uid, now, &v); err != nil {
			return err
		}
		if v.Cycle == nil || v.Cycle.ID != in.CycleID {
			return gorm.ErrRecordNotFound
		}
		c := v.Cycle
		event := CycleEvent{Action: in.Action, CycleID: c.ID, CreatedAt: now}
		if in.Action == "end" {
			if err := tx.Model(c).Update("ended_at", now).Error; err != nil {
				return err
			}
			return tx.Create(&event).Error
		}
		i := slices.IndexFunc(v.Slots, func(x CycleSlot) bool { return x.ID == in.SlotID })
		if i < 0 {
			return gorm.ErrRecordNotFound
		}
		slot = v.Slots[i]
		if slot.WorkoutID != nil || slot.Version != in.Version || slot.Scheduled < v.Today || slot.State != "pending" && in.Action != "undo" {
			return cycleConflict
		}
		next := slot.Schedule
		switch in.Action {
		case "start":
			if slot.Scheduled != v.Today || v.Paused {
				return cycleConflict
			}
			if err := startSlot(tx, uid, c, &slot, now); err != nil {
				return err
			}
			next.State = "started"
		case "accept", "reject":
			p, ok := v.Advice[slot.ID]
			if !ok || p.Key != in.Key || v.Paused || v.Today > p.Expires {
				return cycleConflict
			}
			event.Proposal = &p
			if in.Action == "accept" {
				next = p.After
			}
		case "rest":
			next.State = "rest"
		case "skip":
			next.State = "skipped"
		case "move":
			if _, err := time.Parse(time.DateOnly, in.Date); err != nil || in.Date == slot.Scheduled {
				return invalid
			}
			next.Scheduled = in.Date
		case "undo":
			e := slices.IndexFunc(v.History, func(e CycleEvent) bool {
				return e.ID == in.EventID && e.SlotID != nil && *e.SlotID == slot.ID && e.Version == slot.Version
			})
			if e < 0 || v.Paused {
				return cycleConflict
			}
			old := v.History[e]
			if old.Proposal == nil || !slices.Contains([]string{"accept", "move", "skip", "rest"}, old.Action) {
				return cycleConflict
			}
			next = old.Proposal.Before
		default:
			return invalid
		}
		if next.Scheduled < v.Today || next.Scheduled < c.StartDate || next.Scheduled > c.EndDate || slices.ContainsFunc(v.Slots, func(x CycleSlot) bool { return x.ID != slot.ID && x.Scheduled == next.Scheduled }) {
			return cycleConflict
		}
		if s.clock().Format(time.DateOnly) != v.Today {
			return cycleConflict
		}
		if event.Proposal == nil {
			event.Proposal = &Proposal{Kind: in.Action, Date: slot.Scheduled, Before: slot.Schedule, After: next, Reasons: []string{"本人确认"}, Sources: []string{"calendar"}}
			if in.Action == "undo" {
				event.Proposal.Reasons = []string{fmt.Sprintf("撤销记录 #%d", in.EventID)}
			}
		}
		if in.Action != "reject" {
			if in.Action != "start" {
				slot.Version++
			}
			slot.Schedule = next
			if err := tx.Save(&slot).Error; err != nil {
				return err
			}
		}
		event.SlotID = &slot.ID
		event.Version = slot.Version
		return tx.Create(&event).Error
	}, &sql.TxOptions{Isolation: sql.LevelSerializable})
	return slot, err
}

// Materialize the confirmed targets via the same validation and set builder as manual starts.
func startSlot(tx *gorm.DB, uid uint64, c *Cycle, slot *CycleSlot, now time.Time) error {
	var open int64
	if err := tx.Model(&Workout{}).Where("open_owner=?", uid).Count(&open).Error; err != nil {
		return err
	}
	if open > 0 {
		return conflict
	}
	w := Workout{Summary: Summary{Status: "active", TrainingDate: slot.Scheduled}, UserID: uid, StartedAt: now, Version: 1, StartKey: uuid.NewString()}
	w.PlanID, w.CycleWeek, w.DayIndex = &c.PlanID, &slot.WeekNo, &slot.DayIndex
	if err := buildMoves(nil, &w, slot.DayIndex, slot.Focus, slot.Targets); err != nil {
		return err
	}
	version := fmt.Sprintf("cycle:%d/slot:%d/v%d", c.ID, slot.ID, slot.Version)
	w.PlanVersion = &version
	w.recount()
	if err := tx.Create(&w).Error; err != nil {
		return err
	}
	slot.WorkoutID = &w.ID
	return nil
}
