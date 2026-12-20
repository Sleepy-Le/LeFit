package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lefit/backend/internal/equipment/model"
)

const imageCondition = "image_file_id = ? OR JSON_CONTAINS(guide->'$.step_images', CAST(? AS JSON))"

func (r *gormRepository) SharedImage(ctx context.Context, id, fileID uint64) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.Equipment{}).Where("(id <> ? AND image_file_id = ?) OR JSON_CONTAINS(guide->'$.step_images', CAST(? AS JSON))", id, fileID, fileID).Count(&count).Error
	return count > 0, err
}

// The revision changes in the same commit as the public data. Stale Redis
// entries stay unreachable even if invalidation failed during an outage.
func (r *gormRepository) Revision(ctx context.Context) (string, error) {
	var token string
	err := r.db.WithContext(ctx).Raw("SELECT token FROM catalog_revision WHERE id=1").Scan(&token).Error
	if err == nil && token == "" {
		err = gorm.ErrRecordNotFound
	}
	return token, err
}

func (r *gormRepository) change(ctx context.Context, fn func(*gorm.DB) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := fn(tx); err != nil {
			return err
		}
		return tx.Exec("UPDATE catalog_revision SET token=UUID() WHERE id=1").Error
	})
}

const related = `EXISTS (SELECT 1 FROM equipment_exercises l JOIN exercises x ON x.id=l.exercise_id
 WHERE l.equipment_id=e.id AND x.status='published' AND (%s))`

func filtered(q *gorm.DB, f model.Filter) *gorm.DB {
	if f.CategoryID != nil {
		q = q.Where("e.category_id=?", *f.CategoryID)
	}
	if f.Muscle != "" {
		q = q.Where("JSON_CONTAINS(e.guide->'$.muscles',JSON_QUOTE(?)) OR "+strings.Replace(related, "%s", "JSON_CONTAINS(x.primary_muscles,JSON_QUOTE(?)) OR JSON_CONTAINS(x.secondary_muscles,JSON_QUOTE(?))", 1), f.Muscle, f.Muscle, f.Muscle)
	}
	if f.Query != "" {
		pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(f.Query) + "%"
		codes, _ := json.Marshal(model.MuscleCodes(f.Query))
		terms := `e.name LIKE ? ESCAPE '!' OR e.summary LIKE ? ESCAPE '!' OR
   JSON_SEARCH(e.target_muscles,'one',?,'!') IS NOT NULL OR
   JSON_SEARCH(e.guide->'$.aliases','one',?,'!') IS NOT NULL OR
   JSON_OVERLAPS(e.guide->'$.muscles',?) OR ` + strings.Replace(related, "%s", `x.name LIKE ? ESCAPE '!' OR JSON_SEARCH(x.aliases,'one',?,'!') IS NOT NULL OR
   JSON_OVERLAPS(x.primary_muscles,?) OR JSON_OVERLAPS(x.secondary_muscles,?)`, 1)
		q = q.Where(terms, pattern, pattern, pattern, pattern, string(codes), pattern, pattern, string(codes), string(codes))
	}
	return q
}

func link(tx *gorm.DB, e *model.Equipment) error {
	if e.ExerciseIDs == nil {
		return nil
	}
	if err := tx.Exec("DELETE FROM equipment_exercises WHERE equipment_id=?", e.ID).Error; err != nil {
		return err
	}
	if len(e.ExerciseIDs) == 0 {
		return nil
	}
	rows := make([]map[string]any, 0, len(e.ExerciseIDs))
	for _, id := range e.ExerciseIDs {
		rows = append(rows, map[string]any{"equipment_id": e.ID, "exercise_id": id})
	}
	return tx.Table("equipment_exercises").Create(rows).Error
}

func (r *gormRepository) attach(ctx context.Context, rows []EquipmentRecord, public bool) error {
	if len(rows) == 0 {
		return nil
	}
	byID := map[uint64]*EquipmentRecord{}
	ids := make([]uint64, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		row.Exercises = []model.Exercise{}
		byID[row.ID] = row
		ids = append(ids, row.ID)
	}
	var matches []struct {
		EquipmentID uint64
		model.Exercise
	}
	db := r.db.WithContext(ctx).Table("exercises x").Select("x.*,l.equipment_id").Joins("JOIN equipment_exercises l ON x.id=l.exercise_id").Where("l.equipment_id IN ?", ids)
	if public {
		db = db.Where("x.status='published'")
	}
	if err := db.Order("x.id").Find(&matches).Error; err != nil {
		return err
	}
	for _, m := range matches {
		row := byID[m.EquipmentID]
		row.Exercises = append(row.Exercises, m.Exercise)
	}
	return nil
}

func (r *gormRepository) Exercises(ctx context.Context, public bool) ([]model.Exercise, error) {
	db := r.db.WithContext(ctx)
	var items []model.Exercise
	query := db.Model(&model.Exercise{})
	if public {
		query = query.Where("status='published'")
	}
	if err := query.Order("id").Find(&items).Error; err != nil {
		return nil, err
	}
	var links []struct {
		ExerciseID uint64
		model.Option
	}
	q := db.Table("equipment e").Select("e.id,e.name,l.exercise_id").Joins("JOIN equipment_exercises l ON e.id=l.equipment_id")
	if public {
		q = q.Where("e.status='published'")
	}
	if err := q.Order("e.id").Scan(&links).Error; err != nil {
		return nil, err
	}
	options := map[uint64][]model.Option{}
	for _, l := range links {
		options[l.ExerciseID] = append(options[l.ExerciseID], l.Option)
	}
	result := []model.Exercise{}
	for _, x := range items {
		x.Equipment = append([]model.Option{}, options[x.ID]...)
		if !public || x.Bodyweight || len(x.Equipment) > 0 {
			result = append(result, x)
		}
	}
	return result, nil
}

var ErrInvalidExercise = errors.New("invalid exercise")

func (r *gormRepository) SaveExercise(ctx context.Context, x *model.Exercise) error {
	return r.change(ctx, func(tx *gorm.DB) error {
		if x.ID == 0 {
			return tx.Create(x).Error
		}
		var old model.Exercise
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&old, x.ID).Error; err != nil {
			return err
		}
		if old.PoseCode != nil && x.Name != old.Name {
			return ErrInvalidExercise
		}
		x.PoseCode = old.PoseCode
		x.SeedKey = old.SeedKey
		return tx.Model(&old).Select("*").Omit("id").Updates(x).Error
	})
}
