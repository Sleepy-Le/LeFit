package model

import "strings"

// Codes are stable. A phrase shared by several groups cannot be auto-mapped.
type Muscle struct {
	Code    string   `json:"code"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
}

var Muscles = []Muscle{
	{"chest", "胸肌", []string{"胸", "胸部", "胸大肌", "chest"}},
	{"back", "背肌", []string{"背", "背部", "背阔肌", "back"}},
	{"shoulders", "肩部", []string{"肩", "三角肌", "shoulders"}},
	{"biceps", "肱二头肌", []string{"二头肌", "手臂", "biceps"}},
	{"triceps", "肱三头肌", []string{"三头肌", "手臂", "triceps"}},
	{"core", "核心", []string{"腹肌", "腹部", "核心肌群", "core"}},
	{"glutes", "臀肌", []string{"臀部", "臀大肌", "glutes"}},
	{"quads", "股四头肌", []string{"大腿前侧", "腿部", "大腿", "quads"}},
	{"hamstrings", "腘绳肌", []string{"大腿后侧", "腿部", "大腿", "hamstrings"}},
	{"calves", "小腿", []string{"腓肠肌", "腿部", "calves"}},
}

func MuscleCodes(term string) []string {
	term = strings.TrimSpace(term)
	codes := []string{}
	for _, m := range Muscles {
		for _, word := range append([]string{m.Name, m.Code}, m.Aliases...) {
			if strings.EqualFold(word, term) {
				codes = append(codes, m.Code)
				break
			}
		}
	}
	return codes
}

func ValidMuscle(code string) bool {
	for _, m := range Muscles {
		if code == m.Code {
			return true
		}
	}
	return false
}

type Guide struct {
	Aliases     []string  `json:"aliases" validate:"max=30,dive,required,max=80"`
	Muscles     []string  `json:"muscles" validate:"max=20,unique"`
	Preparation []string  `json:"preparation" validate:"max=50,dive,required,max=500"`
	StepImages  []*uint64 `json:"step_images" validate:"max=50,dive,omitempty,gt=0"`
	Source      string    `json:"source" validate:"max=500"`
}

type ExerciseFields struct {
	Name             string   `json:"name" validate:"required,max=100"`
	Aliases          []string `gorm:"serializer:json" json:"aliases" validate:"max=30,dive,required,max=80"`
	PrimaryMuscles   []string `gorm:"serializer:json" json:"primary_muscles" validate:"min=1,max=10,unique"`
	SecondaryMuscles []string `gorm:"serializer:json" json:"secondary_muscles" validate:"max=10,unique"`
	Bodyweight       bool     `json:"bodyweight"`
	Pattern          string   `json:"pattern" validate:"required,max=64"`
	Steps            string   `json:"steps" validate:"required,max=3000"`
	Source           string   `json:"source" validate:"required,max=500"`
	Status           string   `json:"status" validate:"required,oneof=draft published"`
}

type Exercise struct {
	ID uint64 `json:"id"`
	ExerciseFields
	PoseCode  *string  `json:"pose_code"`
	SeedKey   *string  `json:"-"`
	Equipment []Option `gorm:"-" json:"equipment"`
}

type Option struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

type Filter struct {
	Public     bool
	Query      string
	Muscle     string
	CategoryID *uint64
}
