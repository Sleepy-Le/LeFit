package workout

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/equipment/model"
	equipmentrepo "lefit/backend/internal/equipment/repository"
	catalog "lefit/backend/internal/equipment/service"
	"lefit/backend/internal/memoryqueue"
	"lefit/backend/internal/plan/dto"
	plans "lefit/backend/internal/plan/service"
)

var (
	conflict = &apperr.Error{Code: 2048, Key: "WORKOUT_CONFLICT", Message: "训练状态已变化，请重新加载当前记录", HTTPStatus: 409}
	invalid  = apperr.ErrInvalidInput
	shanghai = time.FixedZone("Asia/Shanghai", 8*3600)
)

type Service struct {
	db         *gorm.DB
	plans      *plans.Service
	invalidate func(context.Context, uint64)
	now        func() time.Time
}

// Keep actual loads, repetitions and other parameters out of slow SQL logs.
type privateLogger struct{ logger.Interface }

func (privateLogger) ParamsFilter(_ context.Context, sql string, _ ...interface{}) (string, []interface{}) {
	return sql, nil
}

func New(db *gorm.DB, p *plans.Service, invalidate func(context.Context, uint64)) *Service {
	db = db.Session(&gorm.Session{Logger: privateLogger{db.Logger}})
	return &Service{db, p, invalidate, time.Now}
}
func (s *Service) clock() time.Time { return s.now().In(shanghai).Truncate(time.Millisecond) }
func detail(tx *gorm.DB, uid uint64) *gorm.DB {
	ordered := func(q *gorm.DB) *gorm.DB { return q.Order("id") }
	return tx.Where("user_id=?", uid).Preload("Moves", ordered).Preload("Moves.Sets", ordered)
}
func (s *Service) Get(ctx context.Context, uid, id uint64) (Workout, error) {
	var w Workout
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return detail(tx, uid).First(&w, id).Error
	})
	return w, err
}

type Start struct {
	Key       string  `json:"key"`
	PlanID    *uint64 `json:"plan_id"`
	CycleWeek *int    `json:"cycle_week"`
	DayIndex  *int    `json:"day_index"`
}

func (s *Service) Start(ctx context.Context, uid uint64, in Start) (Workout, error) {
	var w Workout
	if _, err := uuid.Parse(in.Key); err != nil || len(in.Key) != 36 {
		return w, invalid
	}
	// The adopted template is immutable. Read it before opening the write
	// transaction so a request never needs a second pool connection.
	var plan *dto.PlanDetailView
	if in.PlanID != nil {
		if *in.PlanID == 0 || in.CycleWeek == nil || *in.CycleWeek < 1 || in.DayIndex == nil || *in.DayIndex < 1 || *in.DayIndex > 14 {
			return w, invalid
		}
		var err error
		plan, err = s.plans.Get(ctx, uid, *in.PlanID)
		if err != nil {
			return w, err
		}
	}
	// Serialize creation, including two different browser tabs starting at once.
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockOwner(tx, uid); err != nil {
			return err
		}
		err := detail(tx, uid).Where("start_key=? OR open_owner=?", in.Key, uid).Order("id DESC").First(&w).Error
		if err == nil {
			if w.StartKey != in.Key || !same(w.PlanID, in.PlanID) || !same(w.CycleWeek, in.CycleWeek) || !same(w.DayIndex, in.DayIndex) {
				return conflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		now := s.clock()
		w = Workout{Summary: Summary{Status: "active", TrainingDate: now.Format(time.DateOnly), Title: "自由训练"}, UserID: uid, StartedAt: now, Version: 1, StartKey: in.Key, Moves: []Move{}}
		if in.PlanID != nil {
			var active int64
			if err := tx.Model(&Cycle{}).Where("active_owner=? AND plan_id=?", uid, *in.PlanID).Count(&active).Error; err != nil {
				return err
			}
			if active != 0 {
				return cycleConflict
			}
			if err := fromPlan(plan, tx, &w, in); err != nil {
				return err
			}
		} else if in.CycleWeek != nil || in.DayIndex != nil {
			return invalid
		}
		w.recount()
		return tx.Create(&w).Error
	})
	return w, err
}
func same[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func fromPlan(p *dto.PlanDetailView, tx *gorm.DB, w *Workout, in Start) error {
	if p.Status != "adopted" || *in.CycleWeek > p.CycleWeeks {
		return invalid
	}
	var template struct {
		Schema string `json:"schema_version"`
		Days   []struct {
			Index     int      `json:"day_index"`
			Focus     string   `json:"focus"`
			Exercises []Target `json:"exercises"`
		} `json:"days"`
	}
	if json.Unmarshal(p.PlanJSON, &template) != nil || template.Schema != "1.0" {
		return invalid
	}
	// The plan row is immutable after adoption. Keep its schema and row timestamp.
	version := fmt.Sprintf("1.0@%d", p.CreatedAt.UnixMilli())
	w.PlanID, w.PlanVersion, w.CycleWeek, w.DayIndex = in.PlanID, &version, in.CycleWeek, in.DayIndex
	for _, d := range template.Days {
		if d.Index != *in.DayIndex {
			continue
		}
		if len(w.Moves) > 0 || len(d.Exercises) == 0 || len(d.Exercises) > 20 || utf8.RuneCountInString(d.Focus) > 100 {
			return invalid
		}
		if err := buildMoves(tx, w, d.Index, d.Focus, d.Exercises); err != nil {
			return err
		}
	}
	if len(w.Moves) == 0 {
		return invalid
	}
	return nil
}

func buildMoves(tx *gorm.DB, w *Workout, index int, focus string, targets []Target) error {
	w.Title = fmt.Sprintf("第 %d 周 · 第 %d 天 %s", *w.CycleWeek, index, focus)
	for i := range targets {
		t := &targets[i]
		if t.Sets < 1 || t.Sets > 20 || t.RestSeconds < 0 || t.RestSeconds > 600 || !textOK(t.Name, 100) {
			return invalid
		}
		if tx != nil {
			t.EquipmentName = ""
			if t.EquipmentID != nil {
				if err := tx.Table("equipment").Select("name").Where("id=? AND status='published'", *t.EquipmentID).Scan(&t.EquipmentName).Error; err != nil {
					return err
				}
			}
		}
		m := Move{Target: t, Name: t.Name, ExerciseID: t.ExerciseID, EquipmentID: t.EquipmentID, EquipmentName: t.EquipmentName, RestSeconds: t.RestSeconds}
		for range t.Sets {
			m.Sets = append(m.Sets, Set{Actual: Actual{Status: "pending"}})
		}
		w.Moves = append(w.Moves, m)
	}
	return nil
}

type Command struct {
	PoseSessionID uint64       `json:"pose_session_id,omitempty"`
	Imports       []PoseImport `json:"imports,omitempty"`
	Version       uint64       `json:"version"`
	Action        string       `json:"action"`
	MoveID        uint64       `json:"move_id"`
	SetID         uint64       `json:"set_id"`
	Actual        *Actual      `json:"actual"`
	Feedback      string       `json:"feedback"`
	ExerciseID    *uint64      `json:"exercise_id"`
	EquipmentID   *uint64      `json:"equipment_id"`
	Name          string       `json:"name"`
	Reason        string       `json:"reason"`
	RestSeconds   int          `json:"rest_seconds"`
}

func (s *Service) Change(ctx context.Context, uid, id uint64, c Command) (Workout, error) {
	var w Workout
	if c.Version == 0 {
		return w, invalid
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return w, invalid
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := detail(tx.Clauses(clause.Locking{Strength: "UPDATE"}), uid).First(&w, id).Error; err != nil {
			return err
		}
		if digest == w.LastDigest || c.Action == "finish" && w.Status == "finished" {
			return nil
		}
		if w.Version != c.Version {
			return conflict
		}
		if err := s.apply(ctx, tx, &w, c); err != nil {
			return err
		}
		w.LastDigest = digest
		w.Version++
		w.recount()
		if w.Status == "finished" && w.CompletedSets == 0 {
			return invalid
		}
		if err := tx.Omit(clause.Associations).Save(&w).Error; err != nil {
			return err
		}
		if w.Status == "finished" {
			if err := memoryqueue.Invalidate(tx, uid, w.TrainingDate); err != nil {
				return err
			}
			snapshot, err := json.Marshal(w)
			if err != nil {
				return err
			}
			return tx.Exec("INSERT INTO workout_revisions(workout_id,version,snapshot) VALUES(?,?,?)", id, w.Version, string(snapshot)).Error
		}
		return nil
	})
	if err == nil && w.Status == "finished" && s.invalidate != nil {
		s.invalidate(ctx, uid)
	}
	return w, err
}

func (s *Service) apply(ctx context.Context, tx *gorm.DB, w *Workout, c Command) error {
	now := s.clock()
	switch w.Status {
	case "abandoned":
		return conflict
	case "finished":
		if c.Action != "correct" {
			return conflict
		}
	case "paused":
		if c.Action != "resume" && c.Action != "finish" && c.Action != "abandon" {
			return conflict
		}
		paused := now.Sub(*w.PausedAt)
		w.PausedMs += paused.Milliseconds()
		if w.RestUntil != nil {
			end := w.RestUntil.Add(paused)
			w.RestUntil = &end
		}
		w.PausedAt = nil
	case "active":
		if c.Action == "correct" || c.Action == "resume" {
			return conflict
		}
	}
	switch c.Action {
	case "pause":
		w.Status, w.PausedAt = "paused", &now
	case "resume":
		w.Status = "active"
	case "finish", "abandon":
		if c.Action == "finish" {
			if w.CompletedSets == 0 || utf8.RuneCountInString(c.Feedback) > 500 {
				return invalid
			}
			w.Status, w.Feedback = "finished", strings.TrimSpace(c.Feedback)
		} else {
			w.Status = "abandoned"
		}
		w.EndedAt, w.RestUntil = &now, nil
		w.ElapsedSeconds = max(0, (now.Sub(w.StartedAt).Milliseconds()-w.PausedMs)/1000)
	case "add_move":
		if len(w.Moves) >= 30 || c.RestSeconds < 0 || c.RestSeconds > 600 {
			return invalid
		}
		m := Move{WorkoutID: w.ID, RestSeconds: c.RestSeconds, Sets: []Set{{Actual: Actual{Status: "pending"}}}}
		if err := choose(ctx, tx, &m, c); err != nil {
			return err
		}
		if err := tx.Create(&m).Error; err != nil {
			return err
		}
		w.Moves = append(w.Moves, m)
	case "import_pose", "save", "correct", "remove_set", "add_set", "replace":
		for i := range w.Moves {
			if w.Moves[i].ID == c.MoveID {
				return edit(ctx, tx, w, &w.Moves[i], c, now)
			}
		}
		return apperr.ErrNotFound
	default:
		return invalid
	}
	return nil
}

func edit(ctx context.Context, tx *gorm.DB, w *Workout, m *Move, c Command, now time.Time) error {
	switch c.Action {
	case "import_pose":
		return importPose(tx, w, m, c, now)
	case "replace":
		if m.Target == nil {
			// Free moves have no planned sets. Snapshot the original before the first swap.
			m.Target = &Target{Name: m.Name, ExerciseID: m.ExerciseID, EquipmentID: m.EquipmentID, EquipmentName: m.EquipmentName, RestSeconds: m.RestSeconds}
		}
		if m.Target.ExerciseID == nil || !textOK(c.Reason, 200) || c.ExerciseID == nil {
			return invalid
		}
		for _, set := range m.Sets {
			if set.Status != "pending" {
				return invalid
			}
		}
		if err := choose(ctx, tx, m, c); err != nil {
			return err
		}
		m.ReplacementReason = strings.TrimSpace(c.Reason)
		return tx.Omit(clause.Associations).Save(m).Error
	case "add_set":
		if len(m.Sets) >= 50 {
			return invalid
		}
		a := Set{MoveID: m.ID, Actual: Actual{Status: "pending"}}
		if err := tx.Create(&a).Error; err != nil {
			return err
		}
		m.Sets = append(m.Sets, a)
		return nil
	}
	i := slices.IndexFunc(m.Sets, func(a Set) bool { return a.ID == c.SetID })
	if i < 0 {
		return apperr.ErrNotFound
	}
	a := &m.Sets[i]
	if c.Action == "remove_set" {
		if a.Status != "pending" || len(m.Sets) <= 1 {
			return invalid
		}
		if err := tx.Delete(a).Error; err != nil {
			return err
		}
		m.Sets = slices.Delete(m.Sets, i, i+1)
		return nil
	}
	if c.Actual == nil || c.Actual.validate() != nil {
		return invalid
	}
	if w.Status == "active" && c.Actual.Status == "completed" && a.Status != "completed" {
		end := now.Add(time.Duration(m.RestSeconds) * time.Second)
		w.RestUntil = &end
	}
	a.Actual = *c.Actual
	return tx.Save(a).Error
}

func textOK(s string, n int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= n
}
func choose(ctx context.Context, tx *gorm.DB, m *Move, c Command) error {
	if c.ExerciseID == nil {
		if !textOK(c.Name, 100) || c.EquipmentID != nil {
			return invalid
		}
		m.Name = strings.TrimSpace(c.Name)
		return nil
	}
	items, err := equipmentrepo.New(tx).Exercises(ctx, true)
	if err != nil {
		return err
	}
	if c.Action == "replace" {
		limits := catalog.Limits{}
		if c.EquipmentID != nil {
			limits.Equipment = []uint64{*c.EquipmentID}
		}
		result, err := catalog.Alternatives(items, *m.Target.ExerciseID, limits)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(result.Items, func(choice catalog.Choice) bool { return choice.Exercise.ID == *c.ExerciseID }) {
			return invalid
		}
	}
	for _, x := range items {
		if x.ID != *c.ExerciseID {
			continue
		}
		m.Name, m.ExerciseID, m.EquipmentID, m.EquipmentName = x.Name, c.ExerciseID, c.EquipmentID, ""
		if c.EquipmentID == nil && x.Bodyweight {
			return nil
		}
		if c.EquipmentID != nil {
			i := slices.IndexFunc(x.Equipment, func(o model.Option) bool { return o.ID == *c.EquipmentID })
			if i >= 0 {
				m.EquipmentName = x.Equipment[i].Name
				return nil
			}
		}
	}
	return invalid
}
