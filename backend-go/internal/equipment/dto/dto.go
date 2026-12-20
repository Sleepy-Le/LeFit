package dto

import (
	"time"

	"lefit/backend/internal/equipment/model"
)

type CategoryRequest struct {
	Name      string `json:"name" validate:"required,max=64"`
	SortOrder int    `json:"sort_order" validate:"min=0,max=100000"`
}

type CategoryView struct {
	ID             uint64 `json:"id"`
	Name           string `json:"name"`
	SortOrder      int    `json:"sort_order"`
	EquipmentCount int64  `json:"equipment_count"`
}

type EquipmentRequest struct {
	Guide          *model.Guide `json:"guide"`
	ExerciseIDs    []uint64     `json:"exercise_ids" validate:"max=100,unique,dive,gt=0"`
	SaveAsDraft    bool         `json:"save_as_draft"`
	CategoryID     uint64       `json:"category_id" validate:"required,gt=0"`
	Name           string       `json:"name" validate:"required,max=100"`
	Summary        string       `json:"summary" validate:"required,max=255"`
	ImageFileID    *uint64      `json:"image_file_id" validate:"omitempty,gt=0"`
	UsageSteps     []string     `json:"usage_steps" validate:"omitempty,max=50,dive,required,max=500"`
	TargetMuscles  []string     `json:"target_muscles" validate:"omitempty,max=50,dive,required,max=64"`
	CommonMistakes []string     `json:"common_mistakes" validate:"omitempty,max=50,dive,required,max=500"`
	Precautions    []string     `json:"precautions" validate:"omitempty,max=50,dive,required,max=500"`
}

type EquipmentCardView struct {
	ID           uint64  `json:"id"`
	Name         string  `json:"name"`
	CategoryID   uint64  `json:"category_id"`
	CategoryName string  `json:"category_name"`
	Summary      string  `json:"summary"`
	ImageFileID  *uint64 `json:"image_file_id"`
}

type EquipmentDetailView struct {
	Guide          model.Guide      `json:"guide"`
	Exercises      []model.Exercise `json:"exercises"`
	ID             uint64           `json:"id"`
	Name           string           `json:"name"`
	CategoryID     uint64           `json:"category_id"`
	CategoryName   string           `json:"category_name"`
	Summary        string           `json:"summary"`
	ImageFileID    *uint64          `json:"image_file_id"`
	UsageSteps     []string         `json:"usage_steps"`
	TargetMuscles  []string         `json:"target_muscles"`
	CommonMistakes []string         `json:"common_mistakes"`
	Precautions    []string         `json:"precautions"`
	Status         string           `json:"status"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

type StatusRequest struct {
	Status string `json:"status" validate:"required,oneof=draft published"`
}
