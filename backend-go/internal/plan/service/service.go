package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/pagination"
	"lefit/backend/internal/plan/dto"
	"lefit/backend/internal/plan/model"
	"lefit/backend/internal/plan/repository"
	profilemodel "lefit/backend/internal/profile/model"
	profilerepo "lefit/backend/internal/profile/repository"
)

const summaryWindowDays = 28

type ProfileReader interface {
	GetProfile(ctx context.Context, userID uint64) (*profilemodel.Profile, error)
}

type ActualProvider func(context.Context, uint64) (dto.ActualTrainingView, error)

func (s *Service) WithActualTraining(provider ActualProvider) *Service { s.actual = provider; return s }

type Service struct {
	actual   ActualProvider
	catalog  Catalog
	repo     repository.Repository
	profiles ProfileReader
	log      *slog.Logger
	now      func() time.Time
}

func New(repo repository.Repository, profiles ProfileReader, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, profiles: profiles, log: log, now: time.Now}
}

func (s *Service) CreateFromStructured(
	ctx context.Context,
	userID uint64,
	assistantMessageID string,
	structured []byte,
) (uint64, error) {
	assistantMessageID = strings.TrimSpace(assistantMessageID)
	if assistantMessageID == "" {
		return 0, apperr.ErrAIInvalidOutput.WithCause(errors.New("assistant message id is required"))
	}
	existing, err := s.repo.FindByAssistantMessage(ctx, userID, assistantMessageID)
	if err == nil {
		return existing.ID, nil
	}
	if !errors.Is(err, repository.ErrPlanNotFound) {
		return 0, apperr.ErrInternal.WithCause(err)
	}

	payload, err := parseAndValidate(structured)
	if err != nil {
		return 0, apperr.ErrAIInvalidOutput.WithCause(err)
	}
	profile, err := s.profiles.GetProfile(ctx, userID)
	if errors.Is(err, profilerepo.ErrProfileNotFound) {
		return 0, apperr.ErrProfileNotCompleted
	}
	if err != nil {
		return 0, apperr.ErrInternal.WithCause(err)
	}
	if profile.Goal == "" || profile.ExperienceLevel == "" ||
		profile.WeeklyTrainingDays <= 0 || profile.SessionDurationMin <= 0 {
		return 0, apperr.ErrProfileNotCompleted
	}

	now := s.now()
	ruleVersion := payload.RuleVersion
	if ruleVersion != nil {
		trimmed := strings.TrimSpace(*ruleVersion)
		if trimmed == "" {
			ruleVersion = nil
		} else {
			ruleVersion = &trimmed
		}
	}
	plan := &model.Plan{
		UserID:             userID,
		AssistantMessageID: assistantMessageID,
		Goal:               profile.Goal,
		ExperienceLevel:    profile.ExperienceLevel,
		WeeklyTrainingDays: profile.WeeklyTrainingDays,
		SessionDurationMin: profile.SessionDurationMin,
		CycleWeeks:         payload.CycleWeeks,
		SplitType:          strings.TrimSpace(payload.SplitType),
		PlannedSessions:    len(payload.Days),
		PlannedSets:        plannedSets(payload.Days),
		RuleVersion:        ruleVersion,
		PlanJSON:           string(s.resolve(ctx, structured, true)),
		Status:             model.StatusGenerated,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := s.repo.Create(ctx, plan); err != nil {
		return 0, apperr.ErrInternal.WithCause(err)
	}
	saved, err := s.repo.FindByAssistantMessage(ctx, userID, assistantMessageID)
	if err != nil {
		return 0, apperr.ErrInternal.WithCause(err)
	}
	return saved.ID, nil
}

func (s *Service) List(
	ctx context.Context,
	userID uint64,
	status *string,
	page, size int,
) (*pagination.Page[dto.PlanSummaryView], error) {
	if status != nil {
		normalized := strings.TrimSpace(*status)
		if normalized != model.StatusGenerated && normalized != model.StatusAdopted {
			return nil, apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
				{Field: "status", Message: "status 只能是 generated 或 adopted"},
			})
		}
		status = &normalized
	}
	page, size = pagination.Normalize(page, size)
	rows, total, err := s.repo.List(ctx, userID, status, (page-1)*size, size)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	items := make([]dto.PlanSummaryView, 0, len(rows))
	for i := range rows {
		items = append(items, toSummaryView(&rows[i]))
	}
	return &pagination.Page[dto.PlanSummaryView]{
		Page: page, Size: size, Total: total, Items: items,
	}, nil
}

func (s *Service) Get(ctx context.Context, userID, id uint64) (*dto.PlanDetailView, error) {
	plan, err := s.repo.FindByID(ctx, userID, id)
	if errors.Is(err, repository.ErrPlanNotFound) {
		return nil, apperr.ErrTrainingPlanNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	view := toDetailView(plan)
	view.PlanJSON = s.resolve(ctx, view.PlanJSON, false)
	return view, nil
}

func (s *Service) Adopt(ctx context.Context, userID, id uint64) (*dto.PlanDetailView, error) {
	plan, err := s.repo.Adopt(ctx, userID, id, s.now())
	if errors.Is(err, repository.ErrStale) {
		return nil, apperr.ErrInvalidInput.WithFields([]apperr.FieldError{{Field: "plan", Message: "方案未通过当前安全复核或档案已变化，请核对限制后重新生成"}})
	}
	if errors.Is(err, repository.ErrPlanNotFound) {
		return nil, apperr.ErrTrainingPlanNotFound
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	view := toDetailView(plan)
	view.PlanJSON = s.resolve(ctx, view.PlanJSON, false)
	return view, nil
}

func (s *Service) AdoptedSummary(ctx context.Context, userID uint64) (*dto.AdoptedSummaryView, error) {
	since := s.now().AddDate(0, 0, -summaryWindowDays)
	summary, err := s.repo.AdoptedSummary(ctx, userID, since)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	view := &dto.AdoptedSummaryView{
		Count:           summary.Count,
		PlannedSessions: summary.PlannedSessions,
		PlannedSets:     summary.PlannedSets,
	}
	if summary.Latest != nil {
		view.Latest = &dto.AdoptedPlanView{
			PlanID:     summary.Latest.ID,
			Goal:       summary.Latest.Goal,
			CycleWeeks: summary.Latest.CycleWeeks,
			SplitType:  summary.Latest.SplitType,
			AdoptedAt:  summary.Latest.AdoptedAt,
		}
	}
	return view, nil
}

func (s *Service) TrainingSummary(ctx context.Context, userID uint64) (*dto.TrainingSummaryView, error) {
	adopted, err := s.AdoptedSummary(ctx, userID)
	if err != nil {
		return nil, err
	}
	actual := dto.ActualTrainingView{Reason: "NO_TRAINING_RECORDS"}
	if s.actual != nil {
		actual, err = s.actual(ctx, userID)
		if err != nil {
			return nil, apperr.ErrInternal.WithCause(err)
		}
	}
	return &dto.TrainingSummaryView{
		UserID:         userID,
		WindowDays:     summaryWindowDays,
		ActualTraining: actual,
		Adopted:        *adopted,
	}, nil
}

type planPayload struct {
	SchemaVersion string    `json:"schema_version"`
	CycleWeeks    int       `json:"cycle_weeks"`
	SplitType     string    `json:"split_type"`
	Days          []planDay `json:"days"`
	RuleVersion   *string   `json:"rule_version"`
}

func parseAndValidate(raw []byte) (*planPayload, error) {
	var payload planPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	if payload.SchemaVersion != "1.0" {
		return nil, errors.New("unsupported plan schema_version")
	}
	if payload.CycleWeeks < 1 || payload.CycleWeeks > 52 {
		return nil, errors.New("cycle_weeks out of range")
	}
	if strings.TrimSpace(payload.SplitType) == "" {
		return nil, errors.New("split_type is required")
	}
	if len(payload.Days) < 1 || len(payload.Days) > 14 {
		return nil, errors.New("days must contain 1-14 entries")
	}
	for _, day := range payload.Days {
		if len(day.Exercises) < 1 || len(day.Exercises) > 20 {
			return nil, errors.New("each day must contain 1-20 exercises")
		}
		for _, exercise := range day.Exercises {
			if id := exercise.ExerciseID; id != nil && (*id == 0 || *id > 9007199254740991) {
				return nil, errors.New("exercise_id out of range")
			}
			if exercise.Sets < 1 || exercise.Sets > 20 {
				return nil, errors.New("exercise sets out of range")
			}
		}
	}
	return &payload, nil
}

type planDay struct {
	Exercises []struct {
		Sets       int     `json:"sets"`
		ExerciseID *uint64 `json:"exercise_id"`
	} `json:"exercises"`
}

func plannedSets(days []planDay) int {
	total := 0
	for _, day := range days {
		for _, exercise := range day.Exercises {
			total += exercise.Sets
		}
	}
	return total
}

func toSummaryView(plan *model.Plan) dto.PlanSummaryView {
	return dto.PlanSummaryView{
		ID:                 plan.ID,
		Status:             plan.Status,
		Goal:               plan.Goal,
		ExperienceLevel:    plan.ExperienceLevel,
		WeeklyTrainingDays: plan.WeeklyTrainingDays,
		SessionDurationMin: plan.SessionDurationMin,
		CycleWeeks:         plan.CycleWeeks,
		SplitType:          plan.SplitType,
		PlannedSessions:    plan.PlannedSessions,
		PlannedSets:        plan.PlannedSets,
		RuleVersion:        plan.RuleVersion,
		AdoptedAt:          plan.AdoptedAt,
		CreatedAt:          plan.CreatedAt,
	}
}

func toDetailView(plan *model.Plan) *dto.PlanDetailView {
	return &dto.PlanDetailView{
		PlanSummaryView: toSummaryView(plan),
		PlanJSON:        json.RawMessage(plan.PlanJSON),
	}
}
