package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/common/pagination"
	"lefit/backend/internal/platform/cache"
	"lefit/backend/internal/profile/dto"
	"lefit/backend/internal/profile/model"
	"lefit/backend/internal/profile/repository"
)

type TrainingProvider func(context.Context, uint64) (dto.AIWindowStats, error)

func (s *Service) WithTrainingStatsProvider(provider TrainingProvider) *Service {
	s.training = provider
	return s
}

type Service struct {
	training     TrainingProvider
	repo         repository.Repository
	adoptedPlans AdoptedPlansProvider
	checkins     CheckinStatsProvider
	poses        PoseStatsProvider
	cache        *cache.Cache
	aiContextTTL time.Duration
	log          *slog.Logger
	now          func() time.Time
}

type CheckinStatsProvider func(
	ctx context.Context,
	userID uint64,
) (dto.AICheckinStats, error)

type AdoptedPlansProvider func(
	ctx context.Context,
	userID uint64,
) (dto.AIAdoptedPlans, error)

type PoseStatsProvider func(
	ctx context.Context,
	userID uint64,
) (*dto.AIPoseStats, error)

func New(repo repository.Repository, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, log: log, now: time.Now}
}

func (s *Service) WithAdoptedPlansProvider(provider AdoptedPlansProvider) *Service {
	s.adoptedPlans = provider
	return s
}

func (s *Service) WithCheckinStatsProvider(provider CheckinStatsProvider) *Service {
	s.checkins = provider
	return s
}

func (s *Service) WithPoseStatsProvider(provider PoseStatsProvider) *Service {
	s.poses = provider
	return s
}

func (s *Service) WithCache(cacheClient *cache.Cache, aiContextTTL time.Duration) *Service {
	s.cache = cacheClient
	s.aiContextTTL = aiContextTTL
	return s
}

func (s *Service) InvalidateAIContext(ctx context.Context, userID uint64) {
	if s.cache == nil {
		return
	}
	if err := s.cache.Delete(
		ctx,
		fmt.Sprintf("lefit:cache:profile:ai-context:v1:%d", userID),
	); err != nil {
		s.log.Warn("invalidate ai context failed", "user_id", userID, "error", apperr.LogValue(err))
	}
}

func (s *Service) GetProfile(ctx context.Context, userID uint64) (*dto.ProfileEnvelope, error) {
	profile, err := s.repo.GetProfile(ctx, userID)
	if errors.Is(err, repository.ErrProfileNotFound) {
		return &dto.ProfileEnvelope{Profile: nil, OnboardingCompleted: false}, nil
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return &dto.ProfileEnvelope{Profile: toProfileView(profile), OnboardingCompleted: true}, nil
}

func (s *Service) SaveProfile(ctx context.Context, userID uint64, req dto.ProfileRequest) (*dto.ProfileView, error) {
	if req.BirthYear > s.now().Year() {
		return nil, apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
			{Field: "birth_year", Message: "出生年份不能晚于当前年份"},
		})
	}
	stickerStyle := strings.TrimSpace(req.StickerStyle)
	if stickerStyle == "" {
		if existing, err := s.repo.GetProfile(ctx, userID); err == nil {
			stickerStyle = existing.StickerStyle
		}
	}
	if stickerStyle == "" {
		stickerStyle = "pixel"
	}
	profile := &model.Profile{
		UserID:                 userID,
		Gender:                 req.Gender,
		BirthYear:              req.BirthYear,
		HeightCm:               req.HeightCm,
		CurrentWeightKg:        req.CurrentWeightKg,
		BodyFatPct:             req.BodyFatPct,
		TargetWeightKg:         req.TargetWeightKg,
		ExperienceLevel:        req.ExperienceLevel,
		Goal:                   req.Goal,
		WeeklyTrainingDays:     req.WeeklyTrainingDays,
		SessionDurationMin:     req.SessionDurationMin,
		AvailableEquipment:     marshalUint64s(req.AvailableEquipment),
		DailyCalorieTargetKcal: req.DailyCalorieTargetKcal,
		DailyProteinTargetG:    req.DailyProteinTargetG,
		StickerStyle:           stickerStyle,
	}
	if err := s.repo.SaveProfile(ctx, profile); err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	s.InvalidateAIContext(ctx, userID)
	saved, err := s.repo.GetProfile(ctx, userID)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return toProfileView(saved), nil
}

func (s *Service) UpdateInjuryStatus(ctx context.Context, userID uint64, req dto.InjuryStatusRequest) (*dto.ProfileView, error) {
	if req.Status == model.InjuryNone {
		active, err := s.repo.CountActiveConditions(ctx, userID)
		if err != nil {
			return nil, apperr.ErrInternal.WithCause(err)
		}
		if active > 0 {
			return nil, apperr.ErrInjuryStatusInvalid
		}
	}
	if err := s.repo.UpdateInjuryStatus(ctx, userID, req.Status); err != nil {
		if errors.Is(err, repository.ErrProfileNotFound) {
			return nil, apperr.ErrProfileNotCompleted
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	s.InvalidateAIContext(ctx, userID)
	profile, err := s.repo.GetProfile(ctx, userID)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return toProfileView(profile), nil
}

func (s *Service) AppendMetric(ctx context.Context, userID uint64, req dto.MetricRequest) (*dto.MetricView, error) {
	if req.WeightKg == nil && req.BodyFatPct == nil {
		return nil, apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
			{Field: "weight_kg", Message: "体重和体脂率至少填写一项"},
		})
	}
	now := s.now()
	recordedAt := now
	if req.RecordedAt != nil {
		if req.RecordedAt.After(now) {
			return nil, apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
				{Field: "recorded_at", Message: "测量时间不能晚于当前时间"},
			})
		}
		recordedAt = req.RecordedAt.UTC()
	}
	if _, err := s.repo.GetProfile(ctx, userID); err != nil {
		if errors.Is(err, repository.ErrProfileNotFound) {
			return nil, apperr.ErrProfileNotCompleted
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	metric := &model.BodyMetric{
		UserID:     userID,
		WeightKg:   req.WeightKg,
		BodyFatPct: req.BodyFatPct,
		RecordedAt: recordedAt,
	}
	if err := s.repo.AppendMetric(ctx, metric, req.WeightKg, req.BodyFatPct); err != nil {
		if errors.Is(err, repository.ErrProfileNotFound) {
			return nil, apperr.ErrProfileNotCompleted
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	s.InvalidateAIContext(ctx, userID)
	return toMetricView(metric), nil
}

func (s *Service) ListMetrics(ctx context.Context, userID uint64, page, size int, from, to *time.Time) (*pagination.Page[dto.MetricView], error) {
	page, size = pagination.Normalize(page, size)
	items, total, err := s.repo.ListMetrics(ctx, userID, from, to, (page-1)*size, size)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	views := make([]dto.MetricView, 0, len(items))
	for i := range items {
		views = append(views, *toMetricView(&items[i]))
	}
	return &pagination.Page[dto.MetricView]{Page: page, Size: size, Total: total, Items: views}, nil
}

func (s *Service) ListConditions(ctx context.Context, userID uint64) ([]dto.ConditionView, error) {
	items, err := s.repo.ListConditions(ctx, userID)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	views := make([]dto.ConditionView, 0, len(items))
	for i := range items {
		views = append(views, *toConditionView(&items[i]))
	}
	return views, nil
}

func (s *Service) CreateCondition(ctx context.Context, userID uint64, req dto.ConditionRequest) (*dto.ConditionView, error) {
	if _, err := s.repo.GetProfile(ctx, userID); err != nil {
		if errors.Is(err, repository.ErrProfileNotFound) {
			return nil, apperr.ErrProfileNotCompleted
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	condition := &model.Condition{
		UserID:              userID,
		BodyPart:            strings.TrimSpace(req.BodyPart),
		Description:         strings.TrimSpace(req.Description),
		Status:              req.Status,
		RestrictedMovements: marshalStrings(req.RestrictedMovements),
		DoctorAdviceSummary: req.DoctorAdviceSummary,
	}
	if err := s.repo.CreateCondition(ctx, condition); err != nil {
		if errors.Is(err, repository.ErrProfileNotFound) {
			return nil, apperr.ErrProfileNotCompleted
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	s.InvalidateAIContext(ctx, userID)
	return toConditionView(condition), nil
}

func (s *Service) UpdateCondition(ctx context.Context, userID, conditionID uint64, req dto.ConditionRequest) (*dto.ConditionView, error) {
	condition := &model.Condition{
		ID:                  conditionID,
		UserID:              userID,
		BodyPart:            strings.TrimSpace(req.BodyPart),
		Description:         strings.TrimSpace(req.Description),
		Status:              req.Status,
		RestrictedMovements: marshalStrings(req.RestrictedMovements),
		DoctorAdviceSummary: req.DoctorAdviceSummary,
	}
	if err := s.repo.UpdateCondition(ctx, condition); err != nil {
		if errors.Is(err, repository.ErrConditionNotFound) {
			return nil, apperr.ErrConditionNotFound
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	s.InvalidateAIContext(ctx, userID)
	return toConditionView(condition), nil
}

func toProfileView(profile *model.Profile) *dto.ProfileView {
	return &dto.ProfileView{
		UserID:             profile.UserID,
		Gender:             profile.Gender,
		BirthYear:          profile.BirthYear,
		HeightCm:           profile.HeightCm,
		CurrentWeightKg:    profile.CurrentWeightKg,
		BodyFatPct:         profile.BodyFatPct,
		TargetWeightKg:     profile.TargetWeightKg,
		ExperienceLevel:    profile.ExperienceLevel,
		Goal:               profile.Goal,
		WeeklyTrainingDays: profile.WeeklyTrainingDays,
		SessionDurationMin: profile.SessionDurationMin,
		AvailableEquipment: unmarshalUint64s(profile.AvailableEquipment),
		TargetOrigin:       profile.TargetOrigin, TargetMessageID: profile.TargetMessageID,
		DailyCalorieTargetKcal: profile.DailyCalorieTargetKcal,
		DailyProteinTargetG:    profile.DailyProteinTargetG,
		StickerStyle:           profile.StickerStyle,
		InjuryStatus:           profile.InjuryStatus,
		CreatedAt:              profile.CreatedAt,
		UpdatedAt:              profile.UpdatedAt,
	}
}

func toMetricView(metric *model.BodyMetric) *dto.MetricView {
	return &dto.MetricView{
		ID:         metric.ID,
		WeightKg:   metric.WeightKg,
		BodyFatPct: metric.BodyFatPct,
		RecordedAt: metric.RecordedAt,
	}
}

func toConditionView(condition *model.Condition) *dto.ConditionView {
	return &dto.ConditionView{
		ID:                  condition.ID,
		BodyPart:            condition.BodyPart,
		Description:         condition.Description,
		Status:              condition.Status,
		RestrictedMovements: unmarshalStrings(condition.RestrictedMovements),
		DoctorAdviceSummary: condition.DoctorAdviceSummary,
		CreatedAt:           condition.CreatedAt,
		UpdatedAt:           condition.UpdatedAt,
	}
}

func marshalUint64s(values []uint64) *string {
	if values == nil {
		return nil
	}
	encoded, _ := json.Marshal(values)
	raw := string(encoded)
	return &raw
}

func unmarshalUint64s(raw *string) []uint64 {
	values := make([]uint64, 0)
	if raw == nil || *raw == "" {
		return values
	}
	_ = json.Unmarshal([]byte(*raw), &values)
	return values
}

func marshalStrings(values []string) *string {
	if values == nil {
		return nil
	}
	encoded, _ := json.Marshal(values)
	raw := string(encoded)
	return &raw
}

func unmarshalStrings(raw *string) []string {
	values := make([]string, 0)
	if raw == nil || *raw == "" {
		return values
	}
	_ = json.Unmarshal([]byte(*raw), &values)
	return values
}

func (s *Service) DailyTargets(ctx context.Context, userID uint64) (dto.DailyTargets, error) {
	profile, err := s.repo.GetProfile(ctx, userID)
	if errors.Is(err, repository.ErrProfileNotFound) {
		return dto.DailyTargets{}, nil
	}
	if err != nil {
		return dto.DailyTargets{}, err
	}
	return dto.DailyTargets{Calories: profile.DailyCalorieTargetKcal, Protein: profile.DailyProteinTargetG,
		Origin: profile.TargetOrigin, MessageID: profile.TargetMessageID}, nil
}

func (s *Service) StickerStyle(ctx context.Context, userID uint64) (string, error) {
	profile, err := s.repo.GetProfile(ctx, userID)
	if errors.Is(err, repository.ErrProfileNotFound) {
		return "pixel", nil
	}
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(profile.StickerStyle) == "" {
		return "pixel", nil
	}
	return profile.StickerStyle, nil
}

func (s *Service) UpdateTargets(
	ctx context.Context,
	userID uint64,
	req dto.TargetUpdateRequest,
) (*dto.ProfileView, error) {
	if !req.Confirmed {
		return nil, apperr.ErrInvalidInput.WithFields([]apperr.FieldError{
			{Field: "confirmed", Message: "必须明确确认后才能写入目标"},
		})
	}
	profile, err := s.repo.GetProfile(ctx, userID)
	if errors.Is(err, repository.ErrProfileNotFound) {
		return nil, apperr.ErrProfileNotCompleted
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	profile.TargetMessageID = req.MessageID
	calories := req.DailyCalorieTargetKcal
	protein := req.DailyProteinTargetG
	profile.DailyCalorieTargetKcal = &calories
	profile.DailyProteinTargetG = &protein
	if err := s.repo.SaveProfile(ctx, profile); err != nil {
		if errors.Is(err, apperr.ErrInvalidInput) {
			return nil, apperr.ErrInvalidInput
		}
		return nil, apperr.ErrInternal.WithCause(err)
	}
	s.InvalidateAIContext(ctx, userID)
	saved, err := s.repo.GetProfile(ctx, userID)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}
	return toProfileView(saved), nil
}
