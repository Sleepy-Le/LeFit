package model

import "time"

const (
	StatusDraft     = "draft"
	StatusPublished = "published"
)

type Category struct {
	ID        uint64    `gorm:"column:id;primaryKey"`
	Name      string    `gorm:"column:name"`
	SortOrder int       `gorm:"column:sort_order"`
	CreatedAt time.Time `gorm:"column:created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (Category) TableName() string { return "equipment_categories" }

type Equipment struct {
	Guide          *string   `gorm:"column:guide;type:json"`
	ExerciseIDs    []uint64  `gorm:"-"`
	ID             uint64    `gorm:"column:id;primaryKey"`
	CategoryID     uint64    `gorm:"column:category_id"`
	Name           string    `gorm:"column:name"`
	Summary        string    `gorm:"column:summary"`
	ImageFileID    *uint64   `gorm:"column:image_file_id"`
	UsageSteps     *string   `gorm:"column:usage_steps;type:json"`
	TargetMuscles  *string   `gorm:"column:target_muscles;type:json"`
	CommonMistakes *string   `gorm:"column:common_mistakes;type:json"`
	Precautions    *string   `gorm:"column:precautions;type:json"`
	Status         string    `gorm:"column:status"`
	CreatedAt      time.Time `gorm:"column:created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at"`
}

func (Equipment) TableName() string { return "equipment" }
