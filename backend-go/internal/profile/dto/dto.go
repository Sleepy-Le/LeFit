package dto

import "time"

type ProfileRequest struct {
	Gender                 string   `json:"gender" validate:"required,oneof=male female other"`
	BirthYear              int      `json:"birth_year" validate:"required,min=1900,max=2100"`
	HeightCm               float64  `json:"height_cm" validate:"required,gt=50,lt=300"`
	CurrentWeightKg        float64  `json:"current_weight_kg" validate:"required,gt=20,lt=500"`
	BodyFatPct             *float64 `json:"body_fat_pct" validate:"omitempty,gt=0,lt=100"`
	TargetWeightKg         *float64 `json:"target_weight_kg" validate:"omitempty,gt=20,lt=500"`
	ExperienceLevel        string   `json:"experience_level" validate:"required,oneof=beginner intermediate advanced"`
	Goal                   string   `json:"goal" validate:"required,oneof=fat_loss muscle_gain maintain endurance"`
	WeeklyTrainingDays     int      `json:"weekly_training_days" validate:"required,min=1,max=7"`
	SessionDurationMin     int      `json:"session_duration_min" validate:"required,min=5,max=600"`
	AvailableEquipment     []uint64 `json:"available_equipment" validate:"omitempty,max=50,dive,gt=0"`
	DailyCalorieTargetKcal *int     `json:"daily_calorie_target_kcal" validate:"omitempty,gt=0,lt=20000"`
	DailyProteinTargetG    *int     `json:"daily_protein_target_g" validate:"omitempty,gt=0,lt=2000"`
	StickerStyle           string   `json:"sticker_style" validate:"omitempty,oneof=pixel cutout"`
}

type ProfileView struct {
	TargetOrigin           string    `json:"target_origin"`
	TargetMessageID        string    `json:"target_message_id"`
	UserID                 uint64    `json:"user_id"`
	Gender                 string    `json:"gender"`
	BirthYear              int       `json:"birth_year"`
	HeightCm               float64   `json:"height_cm"`
	CurrentWeightKg        float64   `json:"current_weight_kg"`
	BodyFatPct             *float64  `json:"body_fat_pct"`
	TargetWeightKg         *float64  `json:"target_weight_kg"`
	ExperienceLevel        string    `json:"experience_level"`
	Goal                   string    `json:"goal"`
	WeeklyTrainingDays     int       `json:"weekly_training_days"`
	SessionDurationMin     int       `json:"session_duration_min"`
	AvailableEquipment     []uint64  `json:"available_equipment"`
	DailyCalorieTargetKcal *int      `json:"daily_calorie_target_kcal"`
	DailyProteinTargetG    *int      `json:"daily_protein_target_g"`
	StickerStyle           string    `json:"sticker_style"`
	InjuryStatus           string    `json:"injury_status"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

type ProfileEnvelope struct {
	Profile             *ProfileView `json:"profile"`
	OnboardingCompleted bool         `json:"onboarding_completed"`
}

type MetricRequest struct {
	WeightKg   *float64   `json:"weight_kg" validate:"omitempty,gt=20,lt=500"`
	BodyFatPct *float64   `json:"body_fat_pct" validate:"omitempty,gt=0,lt=100"`
	RecordedAt *time.Time `json:"recorded_at"`
}

type MetricView struct {
	ID         uint64    `json:"id"`
	WeightKg   *float64  `json:"weight_kg"`
	BodyFatPct *float64  `json:"body_fat_pct"`
	RecordedAt time.Time `json:"recorded_at"`
}

type ConditionRequest struct {
	BodyPart            string   `json:"body_part" validate:"required,max=64"`
	Description         string   `json:"description" validate:"required,max=500"`
	Status              string   `json:"status" validate:"required,oneof=active recovered"`
	RestrictedMovements []string `json:"restricted_movements" validate:"omitempty,max=20,dive,required,max=64"`
	DoctorAdviceSummary *string  `json:"doctor_advice_summary" validate:"omitempty,max=1000"`
}

type ConditionView struct {
	ID                  uint64    `json:"id"`
	BodyPart            string    `json:"body_part"`
	Description         string    `json:"description"`
	Status              string    `json:"status"`
	RestrictedMovements []string  `json:"restricted_movements"`
	DoctorAdviceSummary *string   `json:"doctor_advice_summary"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type InjuryStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=none unconfirmed"`
}

type AIContext struct {
	UserID                uint64         `json:"user_id"`
	ProfileCompleted      bool           `json:"profile_completed"`
	MissingFields         []string       `json:"missing_fields"`
	ContextVersion        int64          `json:"context_version"`
	Gender                *string        `json:"gender"`
	BirthYear             *int           `json:"birth_year"`
	HeightCm              *float64       `json:"height_cm"`
	CurrentWeightKg       *float64       `json:"current_weight_kg"`
	ExperienceLevel       *string        `json:"experience_level"`
	Goal                  *string        `json:"goal"`
	WeeklyTrainingDays    *int           `json:"weekly_training_days"`
	SessionDurationMin    *int           `json:"session_duration_min"`
	AvailableEquipmentIDs []uint64       `json:"available_equipment_ids"`
	InjuryStatus          string         `json:"injury_status"`
	ActiveConditions      []AICondition  `json:"active_conditions"`
	MedicalAdviceSummary  string         `json:"medical_advice_summary"`
	TrainingStats         AIWindowStats  `json:"training_stats"`
	PoseStats             AIPoseStats    `json:"pose_stats"`
	CheckinStats          AICheckinStats `json:"checkin_stats"`
	AdoptedPlans          AIAdoptedPlans `json:"adopted_plans"`
	SnapshotMeta          AISnapshotMeta `json:"snapshot_meta"`
}

type AICondition struct {
	BodyPart            string   `json:"body_part"`
	Description         string   `json:"description"`
	RestrictedMovements []string `json:"restricted_movements"`
	DoctorAdviceSummary *string  `json:"doctor_advice_summary"`
}

type AIWindowStats struct {
	Available        bool   `json:"available"`
	Reason           string `json:"reason,omitempty"`
	Recent4WSessions *int   `json:"recent_4w_sessions"`
	Recent4WSets     *int   `json:"recent_4w_sets"`
}

type AIPoseSession struct {
	SessionID    uint64   `json:"session_id"`
	Date         string   `json:"date"`
	QualityScore *float64 `json:"quality_score"`
	Problems     []string `json:"problems"`
}

type AIPoseStats struct {
	Available       bool            `json:"available"`
	Reason          string          `json:"reason,omitempty"`
	RecentSessions  []AIPoseSession `json:"recent_sessions"`
	ProblemTop3     []string        `json:"problem_top3"`
	AvgQualityScore *float64        `json:"avg_quality_score"`
}

type AICheckinStats struct {
	Available           bool   `json:"available"`
	Reason              string `json:"reason,omitempty"`
	Recent7DAvgCalories *int   `json:"recent_7d_avg_calories"`
	Recent7DCheckinDays *int   `json:"recent_7d_checkin_days"`
}

type AIAdoptedPlan struct {
	PlanID     uint64     `json:"plan_id"`
	Goal       string     `json:"goal"`
	CycleWeeks int        `json:"cycle_weeks"`
	SplitType  string     `json:"split_type"`
	AdoptedAt  *time.Time `json:"adopted_at"`
}

type AIAdoptedPlans struct {
	Available       bool           `json:"available"`
	Reason          string         `json:"reason,omitempty"`
	Count           int            `json:"count"`
	PlannedSessions int            `json:"planned_sessions"`
	PlannedSets     int            `json:"planned_sets"`
	Latest          *AIAdoptedPlan `json:"latest"`
}

type AISnapshotMeta struct {
	EstimatedTokens int      `json:"estimated_tokens"`
	Budget          int      `json:"budget"`
	Truncated       bool     `json:"truncated"`
	DroppedFields   []string `json:"dropped_fields"`
	OverBudget      bool     `json:"over_budget"`
}

type TargetUpdateRequest struct {
	MessageID              string `json:"message_id" validate:"omitempty,uuid"`
	DailyCalorieTargetKcal int    `json:"daily_calorie_target_kcal" validate:"required,gt=0,lt=20000"`
	DailyProteinTargetG    int    `json:"daily_protein_target_g" validate:"required,gt=0,lt=2000"`
	Confirmed              bool   `json:"confirmed" validate:"required"`
}

// DailyTargets keeps the displayed values and their source in one snapshot.
type DailyTargets struct {
	Calories, Protein *int
	Origin, MessageID string
}
