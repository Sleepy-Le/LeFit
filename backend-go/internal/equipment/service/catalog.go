package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"gorm.io/gorm"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/equipment/model"
	"lefit/backend/internal/equipment/repository"
)

func (s *Service) Exercises(ctx context.Context, public bool) ([]model.Exercise, error) {
	items, err := s.repo.Exercises(ctx, public)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return items, nil
}

func (s *Service) SaveExercise(ctx context.Context, id uint64, fields model.ExerciseFields) (*model.Exercise, error) {
	fields.Name = strings.TrimSpace(fields.Name)
	fields.Pattern = strings.TrimSpace(fields.Pattern)
	if fields.Name == "" || fields.Pattern == "" || strings.TrimSpace(fields.Source) == "" || strings.TrimSpace(fields.Steps) == "" {
		return nil, apperr.ErrInvalidInput
	}
	if fields.Aliases == nil {
		fields.Aliases = []string{}
	}
	if fields.SecondaryMuscles == nil {
		fields.SecondaryMuscles = []string{}
	}
	for _, alias := range fields.Aliases {
		if strings.TrimSpace(alias) == "" {
			return nil, apperr.ErrInvalidInput
		}
	}
	seen := map[string]bool{}
	for _, code := range append(slices.Clone(fields.PrimaryMuscles), fields.SecondaryMuscles...) {
		if seen[code] || !model.ValidMuscle(code) {
			return nil, apperr.ErrInvalidInput
		}
		seen[code] = true
	}
	x := &model.Exercise{ID: id, ExerciseFields: fields}
	if err := s.repo.SaveExercise(ctx, x); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.ErrNotFound
		}
		if errors.Is(err, repository.ErrInvalidExercise) {
			return nil, apperr.ErrInvalidInput
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	s.invalidateCache(ctx)
	s.invalidateKnowledge(ctx)
	return x, nil
}

type Limits struct {
	Muscle    string   `json:"muscle"`
	Equipment []uint64 `json:"equipment_ids" validate:"max=100,unique,dive,gt=0"`
	Exclude   []uint64 `json:"exclude_exercise_ids" validate:"max=100,unique,dive,gt=0"`
	Avoid     []string `json:"avoid_muscles" validate:"max=10,unique"`
}

type Choice struct {
	Exercise model.Exercise `json:"exercise"`
	Reason   string         `json:"reason"`
}

type Result struct {
	Items  []Choice `json:"items"`
	Reason string   `json:"reason,omitempty"`
}

func Alternatives(items []model.Exercise, id uint64, f Limits) (Result, error) {
	out := Result{Items: []Choice{}}
	for _, m := range f.Avoid {
		if !model.ValidMuscle(m) {
			return out, apperr.ErrInvalidInput
		}
	}
	if f.Muscle != "" && !model.ValidMuscle(f.Muscle) {
		return out, apperr.ErrInvalidInput
	}
	index := slices.IndexFunc(items, func(x model.Exercise) bool { return x.ID == id })
	if index < 0 {
		out.Reason = "原动作不可用，无法判断替代关系。"
		return out, nil
	}
	from := items[index]
	for _, x := range items {
		if x.ID == id || x.Pattern != from.Pattern || x.Pattern == "" || slices.Contains(f.Exclude, x.ID) {
			continue
		}
		if slices.ContainsFunc(f.Avoid, func(code string) bool {
			return slices.Contains(x.PrimaryMuscles, code) || slices.Contains(x.SecondaryMuscles, code)
		}) {
			continue
		}
		muscle := ""
		for _, m := range model.Muscles {
			if (f.Muscle == "" || f.Muscle == m.Code) && slices.Contains(from.PrimaryMuscles, m.Code) && slices.Contains(x.PrimaryMuscles, m.Code) {
				muscle = m.Name
				break
			}
		}
		if muscle == "" {
			continue
		}
		available := []model.Option{}
		method := ""
		for _, opt := range x.Equipment {
			if slices.Contains(f.Equipment, opt.ID) {
				available = append(available, opt)
				method = "可用器械为" + opt.Name
			}
		}
		if x.Bodyweight {
			method = "可以徒手完成"
		}
		if method == "" {
			continue
		}
		x.Equipment = available
		out.Items = append(out.Items, Choice{x, "同为" + x.Pattern + "，主要训练" + muscle + "，" + method + "。"})
	}
	if len(out.Items) == 0 {
		out.Reason = "没有找到动作模式和主要肌群一致、且符合器械及排除条件的动作。"
	}
	return out, nil
}
