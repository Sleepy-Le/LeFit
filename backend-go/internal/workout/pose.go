package workout

import (
	"errors"
	"slices"
	"time"

	"gorm.io/gorm"
	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/pose/model"
)

// A zero target ID is allowed only for an explicit append. Source index 0
// is a real group, so distinguish it from a missing field.
type PoseImport struct {
	SetIndex        *int   `json:"set_index"`
	SetID           uint64 `json:"set_id"`
	Mode            string `json:"mode"`
	Reps            *int   `json:"reps"`
	DurationSeconds *int   `json:"duration_seconds"`
}

// Called under the same workout lock and optimistic version as manual edits.
// An error anywhere in the selection rolls back the entire import.
func importPose(tx *gorm.DB, w *Workout, m *Move, c Command, now time.Time) error {
	if c.PoseSessionID == 0 || len(c.Imports) == 0 || len(c.Imports) > 50 || c.Actual != nil {
		return invalid
	}
	var session model.Session
	err := tx.Where("user_id=? AND workout_id=? AND move_id=?", w.UserID, w.ID, m.ID).First(&session, c.PoseSessionID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperr.ErrPoseSessionNotFound
	}
	if err != nil {
		return err
	}
	if session.Status != model.SessionStatusFinished || session.DataStatus != model.DataStatusComplete {
		return conflict
	}
	var matches int64
	if err := tx.Table("exercises").Where("id=? AND status='published' AND pose_code=?", m.ExerciseID, session.ActionType).Count(&matches).Error; err != nil {
		return err
	}
	if matches != 1 {
		return conflict
	}
	var sets []model.SessionSet
	if err := tx.Where("session_id=?", session.ID).Find(&sets).Error; err != nil {
		return err
	}
	plank := session.ActionType == model.ActionPlank
	for _, in := range c.Imports {
		if in.Mode != "fill" && in.Mode != "merge" && in.Mode != "append" {
			return invalid
		}
		hasReps, hasDuration := in.Reps != nil, in.DurationSeconds != nil
		if in.SetIndex == nil || *in.SetIndex < 0 || hasReps == hasDuration || plank != hasDuration {
			return invalid
		}
		idx := slices.IndexFunc(sets, func(x model.SessionSet) bool { return x.SetIndex == *in.SetIndex })
		if idx < 0 || (plank && sets[idx].DurationMS < 1000) || (!plank && sets[idx].Reps == 0) {
			return invalid
		}
		if slices.ContainsFunc(m.Sets, func(a Set) bool { return same(a.PoseSessionID, &session.ID) && same(a.PoseSetIndex, in.SetIndex) }) {
			return conflict
		}
		if in.Mode == "append" {
			if len(m.Sets) >= 50 || in.SetID != 0 {
				return invalid
			}
			m.Sets = append(m.Sets, Set{MoveID: m.ID, Actual: Actual{Status: "pending"}})
		}
		i := len(m.Sets) - 1
		if in.Mode != "append" {
			i = slices.IndexFunc(m.Sets, func(a Set) bool { return a.ID == in.SetID })
			if i < 0 {
				return apperr.ErrNotFound
			}
		}
		a := &m.Sets[i]
		if a.PoseSessionID != nil || (a.Status == "pending" && in.Mode != "fill" && in.Mode != "append") ||
			(a.Status != "pending" && in.Mode != "merge") {
			return conflict
		}
		// Keep explicitly recorded load, RPE, warmup and bodyweight flags.
		a.Status = "completed"
		if plank {
			a.DurationSeconds = in.DurationSeconds
		} else {
			a.Reps = in.Reps
		}
		if err := a.Actual.validate(); err != nil {
			return err
		}
		a.PoseSessionID = &session.ID
		a.PoseSetIndex = in.SetIndex
		if err := tx.Save(a).Error; err != nil {
			return err
		}
	}
	end := now.Add(time.Duration(m.RestSeconds) * time.Second)
	w.RestUntil = &end
	return nil
}
