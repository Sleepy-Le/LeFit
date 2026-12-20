package daily

import "time"

type Answers struct {
	SleepHours *float64 `json:"sleep_hours"`
	Fatigue    *int     `json:"fatigue"`
	Soreness   []string `json:"soreness"`
	Discomfort *bool    `json:"discomfort"`
	Minutes    *int     `json:"available_minutes"`
	Equipment  []uint64 `json:"equipment_category_ids"`
}
type Input struct {
	Answers
	DietComplete *bool  `json:"diet_complete"`
	FoodVersion  string `json:"food_version"`
	Version      uint64 `json:"version"`
}
type Survey struct {
	Input
	Source    string     `json:"source"`
	UpdatedAt *time.Time `json:"updated_at"`
}
type Baseline struct {
	InjuryStatus string   `json:"injury_status"`
	Active       int      `json:"active_conditions"`
	Minutes      int      `json:"session_duration_min"`
	Equipment    []uint64 `json:"equipment_category_ids"`
	Adopted      bool     `json:"has_adopted_plan"`
}
type Coverage struct {
	Source    string     `json:"source"`
	Available bool       `json:"available"`
	Days      int        `json:"days"`
	UpdatedAt *time.Time `json:"updated_at"`
}
type Grams struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}
type Nutrition struct {
	Coverage
	Entries      int    `json:"entries"`
	KcalMin      *int   `json:"kcal_min"`
	KcalMax      *int   `json:"kcal_max"`
	Protein      *Grams `json:"protein_g"`
	Carbs        *Grams `json:"carbs_g"`
	Fat          *Grams `json:"fat_g"`
	CompleteDays int    `json:"complete_days"`
	PartialDays  int    `json:"partial_days"`
}
type Training struct {
	Coverage
	Sessions   int      `json:"sessions"`
	Planned    int      `json:"planned_sets"`
	Effective  int      `json:"effective_sets"`
	Matched    int      `json:"matched_sets"`
	Completion *float64 `json:"completion_pct"`
	RPECount   int      `json:"rpe_count"`
	AvgRPE     *float64 `json:"avg_rpe"`
}
type Pose struct {
	Coverage
	Reports  int            `json:"reports"`
	Usable   int            `json:"usable"`
	Degraded int            `json:"degraded"`
	Issues   map[string]int `json:"issues"`
}
type SurveyStats struct {
	Coverage
	SleepDays          int      `json:"sleep_days"`
	AvgSleep           *float64 `json:"avg_sleep_hours"`
	FatigueDays        int      `json:"fatigue_days"`
	AvgFatigue         *float64 `json:"avg_fatigue"`
	DiscomfortDays     int      `json:"discomfort_days"`
	DiscomfortAnswered int      `json:"discomfort_answered_days"`
}
type Window struct {
	From     string      `json:"from"`
	To       string      `json:"to"`
	Food     Nutrition   `json:"nutrition"`
	Training Training    `json:"training"`
	Pose     Pose        `json:"pose"`
	Survey   SurveyStats `json:"survey"`
}
type Decision struct {
	RuleVersion string   `json:"rule_version"`
	State       string   `json:"state"`
	Reasons     []string `json:"reasons"`
	Missing     []string `json:"missing"`
	Allowed     []string `json:"allowed_actions"`
}
type View struct {
	Date     string    `json:"date"`
	AsOf     time.Time `json:"as_of"`
	Version  string    `json:"facts_version"`
	Survey   Survey    `json:"survey"`
	Profile  Baseline  `json:"profile"`
	Day      Window    `json:"day"`
	Recent   Window    `json:"recent"`
	Previous Window    `json:"previous"`
	Trend    string    `json:"trend"`
	Decision Decision  `json:"decision"`
}
