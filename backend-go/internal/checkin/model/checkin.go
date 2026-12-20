package model

import "time"

type FoodCheckin struct {
	ID               uint64     `gorm:"column:id;primaryKey"`
	UserID           uint64     `gorm:"column:user_id"`
	RequestID        string     `gorm:"column:request_id"`
	Meal             string     `gorm:"column:meal"`
	OccurredAt       time.Time  `gorm:"column:occurred_at"`
	CheckinDate      string     `gorm:"column:checkin_date"`
	TotalCaloriesMin int        `gorm:"column:total_calories_min"`
	TotalCaloriesMax int        `gorm:"column:total_calories_max"`
	ProteinGMin      *float64   `gorm:"column:protein_g_min"`
	ProteinGMax      *float64   `gorm:"column:protein_g_max"`
	CarbsGMin        *float64   `gorm:"column:carbs_g_min"`
	CarbsGMax        *float64   `gorm:"column:carbs_g_max"`
	FatGMin          *float64   `gorm:"column:fat_g_min"`
	FatGMax          *float64   `gorm:"column:fat_g_max"`
	OriginalFileID   *uint64    `gorm:"column:original_file_id"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	UpdatedAt        time.Time  `gorm:"column:updated_at"`
	Items            []FoodItem `gorm:"foreignKey:CheckinID"`
}

func (FoodCheckin) TableName() string { return "food_checkins" }

type FoodItem struct {
	ID            uint64    `gorm:"column:id;primaryKey"`
	CheckinID     uint64    `gorm:"column:checkin_id"`
	ItemKey       string    `gorm:"column:item_key"`
	ItemName      string    `gorm:"column:item_name"`
	Category      string    `gorm:"column:category"`
	StickerFileID *uint64   `gorm:"column:sticker_file_id"`
	PortionValue  *float64  `gorm:"column:portion_value"`
	PortionUnit   *string   `gorm:"column:portion_unit"`
	CaloriesMin   *int      `gorm:"column:calories_min"`
	CaloriesMax   *int      `gorm:"column:calories_max"`
	ProteinGMin   *float64  `gorm:"column:protein_g_min"`
	ProteinGMax   *float64  `gorm:"column:protein_g_max"`
	CarbsGMin     *float64  `gorm:"column:carbs_g_min"`
	CarbsGMax     *float64  `gorm:"column:carbs_g_max"`
	FatGMin       *float64  `gorm:"column:fat_g_min"`
	FatGMax       *float64  `gorm:"column:fat_g_max"`
	Confidence    *float64  `gorm:"column:confidence"`
	Source        string    `gorm:"column:source"`
	PositionX     float64   `gorm:"column:position_x"`
	PositionY     float64   `gorm:"column:position_y"`
	Scale         float64   `gorm:"column:scale"`
	Rotation      float64   `gorm:"column:rotation"`
	ZIndex        int       `gorm:"column:z_index"`
	CreatedAt     time.Time `gorm:"column:created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at"`
}

func (FoodItem) TableName() string { return "food_checkin_items" }

const (
	CategoryFood    = "food"
	CategoryNonFood = "non_food"

	SourceManual        = "manual"
	SourceRecognition   = "recognition"
	SourceUserCorrected = "user_corrected"
)
