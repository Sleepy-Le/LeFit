package model

import "time"

const (
	InjuryUnconfirmed   = "unconfirmed"
	InjuryNone          = "none"
	InjuryHasConditions = "has_conditions"

	ConditionActive    = "active"
	ConditionRecovered = "recovered"
)

type Profile struct {
	TargetOrigin           string
	TargetMessageID        string
	UserID                 uint64    `gorm:"column:user_id;primaryKey"`
	Gender                 string    `gorm:"column:gender"`
	BirthYear              int       `gorm:"column:birth_year"`
	HeightCm               float64   `gorm:"column:height_cm"`
	CurrentWeightKg        float64   `gorm:"column:current_weight_kg"`
	BodyFatPct             *float64  `gorm:"column:body_fat_pct"`
	TargetWeightKg         *float64  `gorm:"column:target_weight_kg"`
	ExperienceLevel        string    `gorm:"column:experience_level"`
	Goal                   string    `gorm:"column:goal"`
	WeeklyTrainingDays     int       `gorm:"column:weekly_training_days"`
	SessionDurationMin     int       `gorm:"column:session_duration_min"`
	AvailableEquipment     *string   `gorm:"column:available_equipment;type:json"`
	DailyCalorieTargetKcal *int      `gorm:"column:daily_calorie_target_kcal"`
	DailyProteinTargetG    *int      `gorm:"column:daily_protein_target_g"`
	StickerStyle           string    `gorm:"column:sticker_style"`
	InjuryStatus           string    `gorm:"column:injury_status"`
	CreatedAt              time.Time `gorm:"column:created_at"`
	UpdatedAt              time.Time `gorm:"column:updated_at"`
}

func (Profile) TableName() string { return "user_profiles" }

type BodyMetric struct {
	ID         uint64    `gorm:"column:id;primaryKey"`
	UserID     uint64    `gorm:"column:user_id"`
	WeightKg   *float64  `gorm:"column:weight_kg"`
	BodyFatPct *float64  `gorm:"column:body_fat_pct"`
	RecordedAt time.Time `gorm:"column:recorded_at"`
	CreatedAt  time.Time `gorm:"column:created_at"`
}

func (BodyMetric) TableName() string { return "user_body_metrics" }

type Condition struct {
	ID                  uint64    `gorm:"column:id;primaryKey"`
	UserID              uint64    `gorm:"column:user_id"`
	BodyPart            string    `gorm:"column:body_part"`
	Description         string    `gorm:"column:description"`
	Status              string    `gorm:"column:status"`
	RestrictedMovements *string   `gorm:"column:restricted_movements;type:json"`
	DoctorAdviceSummary *string   `gorm:"column:doctor_advice_summary"`
	CreatedAt           time.Time `gorm:"column:created_at"`
	UpdatedAt           time.Time `gorm:"column:updated_at"`
}

func (Condition) TableName() string { return "user_conditions" }
