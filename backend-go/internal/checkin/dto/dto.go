package dto

import "time"

type RecognizeRequest struct {
	FileID   uint64 `json:"file_id" validate:"required,gt=0"`
	Question string `json:"question" validate:"omitempty,max=2000"`
}

type RecognitionItem struct {
	ItemKey       string   `json:"item_key"`
	Name          string   `json:"name"`
	Category      string   `json:"category"`
	PortionValue  *float64 `json:"portion_value"`
	PortionUnit   *string  `json:"portion_unit"`
	CaloriesMin   *int     `json:"calories_min"`
	CaloriesMax   *int     `json:"calories_max"`
	ProteinGMin   *float64 `json:"protein_g_min"`
	ProteinGMax   *float64 `json:"protein_g_max"`
	CarbsGMin     *float64 `json:"carbs_g_min"`
	CarbsGMax     *float64 `json:"carbs_g_max"`
	FatGMin       *float64 `json:"fat_g_min"`
	FatGMax       *float64 `json:"fat_g_max"`
	Confidence    *float64 `json:"confidence"`
	Basis         string   `json:"basis"`
	SourceType    string   `json:"source_type"`
	SourceRef     *string  `json:"source_ref"`
	StickerFileID *uint64  `json:"sticker_file_id,omitempty"`
	StickerStatus string   `json:"sticker_status,omitempty"`
}

type RecognitionView struct {
	Reference             string            `json:"reference"`
	RecognitionToken      string            `json:"recognition_token"`
	ExpiresIn             int64             `json:"expires_in"`
	Items                 []RecognitionItem `json:"items"`
	TotalCaloriesMin      int               `json:"total_calories_min"`
	TotalCaloriesMax      int               `json:"total_calories_max"`
	ProteinGMin           *float64          `json:"protein_g_min"`
	ProteinGMax           *float64          `json:"protein_g_max"`
	CarbsGMin             *float64          `json:"carbs_g_min"`
	CarbsGMax             *float64          `json:"carbs_g_max"`
	FatGMin               *float64          `json:"fat_g_min"`
	FatGMax               *float64          `json:"fat_g_max"`
	Assumptions           []string          `json:"assumptions"`
	NeedsClarification    bool              `json:"needs_clarification"`
	ClarificationQuestion *string           `json:"clarification_question"`
}

type CorrectionItem struct {
	ItemKey      string   `json:"item_key" validate:"required"`
	Name         string   `json:"name" validate:"required,max=100"`
	Category     string   `json:"category" validate:"required,oneof=food non_food"`
	PortionValue *float64 `json:"portion_value" validate:"omitempty,gt=0"`
	PortionUnit  *string  `json:"portion_unit" validate:"omitempty,max=32"`
}

type RecalculateRequest struct {
	Revision         uint64           `json:"revision" validate:"lte=9007199254740991"`
	RecognitionToken string           `json:"recognition_token" validate:"required"`
	Items            []CorrectionItem `json:"items" validate:"required,min=1,max=20,dive"`
}

type ConfirmRequest struct {
	Reviewed         bool          `json:"reviewed"`
	RequestID        string        `json:"request_id" validate:"required,uuid"`
	Meal             string        `json:"meal" validate:"required,oneof=breakfast lunch dinner snack"`
	OccurredAt       time.Time     `json:"occurred_at" validate:"required"`
	RecognitionToken string        `json:"recognition_token" validate:"required"`
	Items            []ConfirmItem `json:"items" validate:"required,min=1,max=20,dive"`
}

type ConfirmItem struct {
	ItemKey       string   `json:"item_key" validate:"required"`
	Name          string   `json:"name" validate:"required,max=100"`
	Category      string   `json:"category" validate:"required,oneof=food non_food"`
	PortionValue  *float64 `json:"portion_value" validate:"omitempty,gt=0"`
	PortionUnit   *string  `json:"portion_unit" validate:"omitempty,max=32"`
	StickerFileID *uint64  `json:"sticker_file_id" validate:"omitempty,gt=0"`
	PositionX     float64  `json:"position_x" validate:"gte=0,lte=1"`
	PositionY     float64  `json:"position_y" validate:"gte=0,lte=1"`
	Scale         float64  `json:"scale" validate:"gt=0,lte=10"`
	Rotation      float64  `json:"rotation" validate:"gte=-360,lte=360"`
	ZIndex        int      `json:"z_index" validate:"gte=0,lte=1000"`
}

type CheckinItemView struct {
	ID            uint64   `json:"id"`
	ItemKey       string   `json:"item_key"`
	Name          string   `json:"name"`
	Category      string   `json:"category"`
	StickerFileID *uint64  `json:"sticker_file_id"`
	PortionValue  *float64 `json:"portion_value"`
	PortionUnit   *string  `json:"portion_unit"`
	CaloriesMin   *int     `json:"calories_min"`
	CaloriesMax   *int     `json:"calories_max"`
	ProteinGMin   *float64 `json:"protein_g_min"`
	ProteinGMax   *float64 `json:"protein_g_max"`
	CarbsGMin     *float64 `json:"carbs_g_min"`
	CarbsGMax     *float64 `json:"carbs_g_max"`
	FatGMin       *float64 `json:"fat_g_min"`
	FatGMax       *float64 `json:"fat_g_max"`
	Confidence    *float64 `json:"confidence"`
	Source        string   `json:"source"`
	PositionX     float64  `json:"position_x"`
	PositionY     float64  `json:"position_y"`
	Scale         float64  `json:"scale"`
	Rotation      float64  `json:"rotation"`
	ZIndex        int      `json:"z_index"`
}

type CheckinView struct {
	ID               uint64            `json:"id"`
	Meal             string            `json:"meal"`
	OccurredAt       time.Time         `json:"occurred_at"`
	CheckinDate      string            `json:"checkin_date"`
	TotalCaloriesMin int               `json:"total_calories_min"`
	TotalCaloriesMax int               `json:"total_calories_max"`
	ProteinGMin      *float64          `json:"protein_g_min"`
	ProteinGMax      *float64          `json:"protein_g_max"`
	CarbsGMin        *float64          `json:"carbs_g_min"`
	CarbsGMax        *float64          `json:"carbs_g_max"`
	FatGMin          *float64          `json:"fat_g_min"`
	FatGMax          *float64          `json:"fat_g_max"`
	OriginalFileID   *uint64           `json:"original_file_id"`
	Items            []CheckinItemView `json:"items"`
}

type LayoutItem struct {
	ItemID    uint64  `json:"item_id" validate:"required,gt=0"`
	PositionX float64 `json:"position_x" validate:"gte=0,lte=1"`
	PositionY float64 `json:"position_y" validate:"gte=0,lte=1"`
	Scale     float64 `json:"scale" validate:"gt=0,lte=10"`
	Rotation  float64 `json:"rotation" validate:"gte=-360,lte=360"`
	ZIndex    int     `json:"z_index" validate:"gte=0,lte=1000"`
}

type LayoutRequest struct {
	Items []LayoutItem `json:"items" validate:"required,min=1,max=20,dive"`
}

type SummaryView struct {
	TargetOrigin      string   `json:"target_origin,omitempty"`
	TargetMessageID   string   `json:"target_message_id,omitempty"`
	CaloriesKnown     bool     `json:"calories_known"`
	NutritionStatus   string   `json:"nutrition_status"`
	Date              string   `json:"date"`
	TotalCaloriesMin  int      `json:"total_calories_min"`
	TotalCaloriesMax  int      `json:"total_calories_max"`
	ProteinGMin       *float64 `json:"protein_g_min"`
	ProteinGMax       *float64 `json:"protein_g_max"`
	CarbsGMin         *float64 `json:"carbs_g_min"`
	CarbsGMax         *float64 `json:"carbs_g_max"`
	FatGMin           *float64 `json:"fat_g_min"`
	FatGMax           *float64 `json:"fat_g_max"`
	CalorieTargetKcal *int     `json:"calorie_target_kcal"`
	CalorieDeltaKcal  *int     `json:"calorie_delta_kcal"`
	ProteinTargetG    *int     `json:"protein_target_g"`
	ProteinDeltaG     *int     `json:"protein_delta_g"`
	CheckinCount      int      `json:"checkin_count"`
	StickerCount      int      `json:"sticker_count"`
	NonFoodCount      int      `json:"non_food_count"`
	StreakDays        int      `json:"streak_days"`
}

type CalendarDay struct {
	CaloriesKnown    bool    `json:"calories_known"`
	NutritionStatus  string  `json:"nutrition_status"`
	Date             string  `json:"date"`
	CheckinCount     int     `json:"checkin_count"`
	StickerCount     int     `json:"sticker_count"`
	TotalCaloriesMin int     `json:"total_calories_min"`
	TotalCaloriesMax int     `json:"total_calories_max"`
	CoverFileID      *uint64 `json:"cover_file_id"`
}

type RecentCheckin struct {
	Date             string   `json:"date"`
	Meal             string   `json:"meal"`
	TotalCaloriesMin int      `json:"total_calories_min"`
	TotalCaloriesMax int      `json:"total_calories_max"`
	Items            []string `json:"items"`
}

type CheckinStats struct {
	NutritionStatus string          `json:"nutrition_status"`
	Available       bool            `json:"available"`
	Days            int             `json:"days"`
	CheckinDays     int             `json:"checkin_days"`
	AvgCaloriesMin  *int            `json:"avg_calories_min"`
	AvgCaloriesMax  *int            `json:"avg_calories_max"`
	AvgProteinG     *float64        `json:"avg_protein_g"`
	Recent          []RecentCheckin `json:"recent"`
}

type EntryItem struct {
	ID           uint64   `json:"id"`
	Name         string   `json:"name" validate:"required,max=100"`
	Category     string   `json:"category" validate:"required,oneof=food non_food"`
	PortionValue *float64 `json:"portion_value" validate:"omitempty,gt=0,lte=999999.99"`
	PortionUnit  *string  `json:"portion_unit" validate:"omitempty,max=32"`
	CaloriesMin  *int     `json:"calories_min"`
	CaloriesMax  *int     `json:"calories_max"`
	ProteinGMin  *float64 `json:"protein_g_min"`
	ProteinGMax  *float64 `json:"protein_g_max"`
	CarbsGMin    *float64 `json:"carbs_g_min"`
	CarbsGMax    *float64 `json:"carbs_g_max"`
	FatGMin      *float64 `json:"fat_g_min"`
	FatGMax      *float64 `json:"fat_g_max"`
}

type EntryRequest struct {
	RequestID  string      `json:"request_id" validate:"required,uuid"`
	Meal       string      `json:"meal" validate:"required,oneof=breakfast lunch dinner snack"`
	OccurredAt time.Time   `json:"occurred_at" validate:"required"`
	Items      []EntryItem `json:"items" validate:"required,min=1,max=20,dive"`
}
