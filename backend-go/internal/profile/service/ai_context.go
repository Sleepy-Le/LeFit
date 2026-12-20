package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"lefit/backend/internal/privacy"
	"strings"
	"time"
	"unicode/utf8"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/platform/cache"
	"lefit/backend/internal/profile/dto"
	"lefit/backend/internal/profile/model"
	"lefit/backend/internal/profile/repository"
)

const (
	snapshotTokenBudget   = 1200
	maxConditionTextRunes = 200
	maxEquipmentIDs       = 20
)

func (s *Service) AIContext(ctx context.Context, userID uint64) (*dto.AIContext, error) {
	key := fmt.Sprintf("lefit:cache:profile:ai-context:v1:%d", userID)
	ttl := s.aiContextTTL
	if privacy.Bound(ctx) {
		key += ":" + privacy.Token(ctx)
		ttl = 0
	}
	base, err := cache.GetOrLoad(ctx, s.cache, key, ttl, func(
		loadCtx context.Context,
	) (*dto.AIContext, error) {
		return s.buildAIContext(loadCtx, userID)
	})
	if err != nil || s.training == nil {
		return base, err
	}
	// Read live totals after the cached profile to survive failed invalidation and midnight.
	snapshot := *base
	stats, err := s.training(ctx, userID)
	if err != nil {
		stats = unavailableTrainingStats("TRAINING_STATS_UNAVAILABLE")
	}
	snapshot.TrainingStats = stats
	snapshot.SnapshotMeta.EstimatedTokens = estimateAIContextTokens(&snapshot)
	if snapshot.SnapshotMeta.EstimatedTokens > snapshotTokenBudget && stats.Available {
		snapshot.TrainingStats = unavailableTrainingStats("TRUNCATED")
		snapshot.SnapshotMeta.DroppedFields = append(append([]string{}, base.SnapshotMeta.DroppedFields...), "training_stats")
		snapshot.SnapshotMeta.Truncated = true
		snapshot.SnapshotMeta.EstimatedTokens = estimateAIContextTokens(&snapshot)
	}
	return &snapshot, nil
}

func (s *Service) buildAIContext(ctx context.Context, userID uint64) (*dto.AIContext, error) {
	profile, err := s.repo.GetProfile(ctx, userID)
	if errors.Is(err, repository.ErrProfileNotFound) {
		snapshot := emptyAIContext(userID)
		s.applyAdoptedPlans(ctx, userID, snapshot)
		s.applyCheckinStats(ctx, userID, snapshot)
		s.applyPoseStats(ctx, userID, snapshot)
		return fitAIContext(snapshot), nil
	}
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}

	conditions, err := s.repo.ListConditions(ctx, userID)
	if err != nil {
		return nil, apperr.ErrInternal.WithCause(err)
	}

	active := make([]dto.AICondition, 0)
	contextVersion := timeMillis(profile.UpdatedAt)
	for i := range conditions {
		if conditions[i].Status != model.ConditionActive {
			continue
		}
		active = append(active, dto.AICondition{
			BodyPart:            conditions[i].BodyPart,
			Description:         conditions[i].Description,
			RestrictedMovements: unmarshalStrings(conditions[i].RestrictedMovements),
			DoctorAdviceSummary: conditions[i].DoctorAdviceSummary,
		})
		if version := timeMillis(conditions[i].UpdatedAt); version > contextVersion {
			contextVersion = version
		}
	}

	gender := profile.Gender
	birthYear := profile.BirthYear
	heightCm := profile.HeightCm
	currentWeightKg := profile.CurrentWeightKg
	experienceLevel := profile.ExperienceLevel
	goal := profile.Goal
	weeklyTrainingDays := profile.WeeklyTrainingDays
	sessionDurationMin := profile.SessionDurationMin

	snapshot := &dto.AIContext{
		UserID:                userID,
		ProfileCompleted:      true,
		MissingFields:         []string{},
		ContextVersion:        contextVersion,
		Gender:                &gender,
		BirthYear:             &birthYear,
		HeightCm:              &heightCm,
		CurrentWeightKg:       &currentWeightKg,
		ExperienceLevel:       &experienceLevel,
		Goal:                  &goal,
		WeeklyTrainingDays:    &weeklyTrainingDays,
		SessionDurationMin:    &sessionDurationMin,
		AvailableEquipmentIDs: unmarshalUint64s(profile.AvailableEquipment),
		InjuryStatus:          profile.InjuryStatus,
		ActiveConditions:      active,
		MedicalAdviceSummary:  medicalAdviceSummary(profile, active),
		TrainingStats:         unavailableTrainingStats("NO_TRAINING_RECORDS"),
		PoseStats:             unavailablePoseStats("POSE_FEATURE_NOT_AVAILABLE"),
		CheckinStats:          unavailableCheckinStats("CHECKIN_FEATURE_NOT_AVAILABLE"),
		AdoptedPlans:          unavailableAdoptedPlans("PLAN_FEATURE_NOT_AVAILABLE"),
	}
	s.applyAdoptedPlans(ctx, userID, snapshot)
	s.applyCheckinStats(ctx, userID, snapshot)
	s.applyPoseStats(ctx, userID, snapshot)
	return fitAIContext(snapshot), nil
}

func emptyAIContext(userID uint64) *dto.AIContext {
	return &dto.AIContext{
		UserID:           userID,
		ProfileCompleted: false,
		MissingFields: []string{
			"profile",
			"experience_level",
			"goal",
			"weekly_training_days",
			"session_duration_min",
			"available_equipment",
		},
		ContextVersion:        0,
		ExperienceLevel:       nil,
		Goal:                  nil,
		WeeklyTrainingDays:    nil,
		SessionDurationMin:    nil,
		AvailableEquipmentIDs: nil,
		InjuryStatus:          model.InjuryUnconfirmed,
		ActiveConditions:      []dto.AICondition{},
		MedicalAdviceSummary:  "伤病状态尚未确认，不能默认健康",
		TrainingStats:         unavailableTrainingStats("NO_TRAINING_RECORDS"),
		PoseStats:             unavailablePoseStats("POSE_FEATURE_NOT_AVAILABLE"),
		CheckinStats:          unavailableCheckinStats("CHECKIN_FEATURE_NOT_AVAILABLE"),
		AdoptedPlans:          unavailableAdoptedPlans("PLAN_FEATURE_NOT_AVAILABLE"),
	}
}

func (s *Service) applyAdoptedPlans(
	ctx context.Context,
	userID uint64,
	snapshot *dto.AIContext,
) {
	if s.adoptedPlans == nil {
		return
	}
	view, err := s.adoptedPlans(ctx, userID)
	if err != nil {
		s.log.Warn("load adopted plan summary failed", "user_id", userID, "error", err)
		snapshot.AdoptedPlans = unavailableAdoptedPlans("PLAN_SUMMARY_UNAVAILABLE")
		return
	}
	view.Available = true
	view.Reason = ""
	snapshot.AdoptedPlans = view
}

func (s *Service) applyCheckinStats(
	ctx context.Context,
	userID uint64,
	snapshot *dto.AIContext,
) {
	if s.checkins == nil {
		return
	}
	stats, err := s.checkins(ctx, userID)
	if err != nil {
		s.log.Warn("load checkin stats failed", "user_id", userID, "error", err)
		snapshot.CheckinStats = unavailableCheckinStats("CHECKIN_STATS_UNAVAILABLE")
		return
	}
	if !stats.Available {
		snapshot.CheckinStats = unavailableCheckinStats("NO_CHECKIN_RECORDS")
		return
	}
	snapshot.CheckinStats = stats
}

func medicalAdviceSummary(profile *model.Profile, active []dto.AICondition) string {
	switch profile.InjuryStatus {
	case model.InjuryNone:
		return "用户已确认无伤病或医生限制"
	case model.InjuryUnconfirmed:
		return "伤病状态尚未确认，不能默认健康"
	}

	advice := make([]string, 0, len(active))
	for i := range active {
		if active[i].DoctorAdviceSummary == nil {
			continue
		}
		summary := strings.TrimSpace(*active[i].DoctorAdviceSummary)
		if summary != "" {
			advice = append(advice, summary)
		}
	}
	if len(advice) > 0 {
		return strings.Join(advice, "；")
	}
	if len(active) == 0 {
		return "用户标记存在伤病记录，但未提供 active 条件"
	}
	return "用户未填写医生建议"
}

func refreshMedicalAdviceSummary(snapshot *dto.AIContext) {
	switch snapshot.InjuryStatus {
	case model.InjuryNone:
		snapshot.MedicalAdviceSummary = "用户已确认无伤病或医生限制"
		return
	case model.InjuryUnconfirmed:
		snapshot.MedicalAdviceSummary = "伤病状态尚未确认，不能默认健康"
		return
	}

	advice := make([]string, 0, len(snapshot.ActiveConditions))
	for i := range snapshot.ActiveConditions {
		if snapshot.ActiveConditions[i].DoctorAdviceSummary == nil {
			continue
		}
		summary := strings.TrimSpace(*snapshot.ActiveConditions[i].DoctorAdviceSummary)
		if summary != "" {
			advice = append(advice, summary)
		}
	}
	if len(advice) > 0 {
		snapshot.MedicalAdviceSummary = strings.Join(advice, "；")
	}
}

func fitAIContext(snapshot *dto.AIContext) *dto.AIContext {
	if snapshot.MissingFields == nil {
		snapshot.MissingFields = []string{}
	}
	if snapshot.ActiveConditions == nil {
		snapshot.ActiveConditions = []dto.AICondition{}
	}
	if snapshot.PoseStats.RecentSessions == nil {
		snapshot.PoseStats.RecentSessions = []dto.AIPoseSession{}
	}
	if snapshot.PoseStats.ProblemTop3 == nil {
		snapshot.PoseStats.ProblemTop3 = []string{}
	}

	snapshot.SnapshotMeta = dto.AISnapshotMeta{
		Budget:        snapshotTokenBudget,
		DroppedFields: []string{},
	}
	dropped := make([]string, 0, 8)
	drop := func(name string, apply func()) {
		apply()
		for _, existing := range dropped {
			if existing == name {
				return
			}
		}
		dropped = append(dropped, name)
	}

	if estimateAIContextTokens(snapshot) > snapshotTokenBudget {
		if snapshot.TrainingStats.Available {
			drop("training_stats", func() {
				snapshot.TrainingStats = unavailableTrainingStats("TRUNCATED")
			})
		}
	}
	if estimateAIContextTokens(snapshot) > snapshotTokenBudget {
		if snapshot.CheckinStats.Available {
			drop("checkin_stats", func() {
				snapshot.CheckinStats = unavailableCheckinStats("TRUNCATED")
			})
		}
	}
	if estimateAIContextTokens(snapshot) > snapshotTokenBudget {
		if snapshot.PoseStats.Available {
			drop("pose_stats", func() {
				snapshot.PoseStats = unavailablePoseStats("TRUNCATED")
			})
		}
	}
	if estimateAIContextTokens(snapshot) > snapshotTokenBudget {
		if snapshot.AdoptedPlans.Available {
			drop("adopted_plans", func() {
				snapshot.AdoptedPlans = unavailableAdoptedPlans("TRUNCATED")
			})
		}
	}
	if estimateAIContextTokens(snapshot) > snapshotTokenBudget {
		if truncateConditionText(snapshot.ActiveConditions, maxConditionTextRunes) {
			refreshMedicalAdviceSummary(snapshot)
			drop("active_conditions.text", func() {})
		}
	}
	if estimateAIContextTokens(snapshot) > snapshotTokenBudget && len(snapshot.AvailableEquipmentIDs) > maxEquipmentIDs {
		snapshot.AvailableEquipmentIDs = snapshot.AvailableEquipmentIDs[:maxEquipmentIDs]
		drop("available_equipment_ids", func() {})
	}

	snapshot.SnapshotMeta.DroppedFields = dropped
	snapshot.SnapshotMeta.Truncated = len(dropped) > 0
	snapshot.SnapshotMeta.EstimatedTokens = estimateAIContextTokens(snapshot)
	if snapshot.SnapshotMeta.EstimatedTokens > snapshotTokenBudget {
		snapshot.SnapshotMeta.OverBudget = true
	}
	return snapshot
}

func truncateConditionText(conditions []dto.AICondition, limit int) bool {
	changed := false
	for i := range conditions {
		if utf8.RuneCountInString(conditions[i].Description) > limit {
			conditions[i].Description = truncateText(conditions[i].Description, limit)
			changed = true
		}
		if conditions[i].DoctorAdviceSummary == nil {
			continue
		}
		advice := *conditions[i].DoctorAdviceSummary
		if utf8.RuneCountInString(advice) > limit {
			trimmed := truncateText(advice, limit)
			conditions[i].DoctorAdviceSummary = &trimmed
			changed = true
		}
	}
	return changed
}

func estimateAIContextTokens(snapshot *dto.AIContext) int {
	clone := *snapshot
	clone.SnapshotMeta = dto.AISnapshotMeta{Budget: snapshotTokenBudget}
	raw, err := json.Marshal(&clone)
	if err != nil {
		return 0
	}
	return estimateTokens(string(raw))
}

func estimateTokens(value string) int {
	tokens := 0
	asciiRun := 0
	for _, r := range value {
		if r < 128 {
			asciiRun++
			if asciiRun == 4 {
				tokens++
				asciiRun = 0
			}
			continue
		}
		if asciiRun > 0 {
			tokens++
			asciiRun = 0
		}
		tokens++
	}
	if asciiRun > 0 {
		tokens++
	}
	return tokens
}

func truncateText(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func timeMillis(value time.Time) int64 {
	if value.IsZero() {
		return 0
	}
	return value.UnixMilli()
}

func unavailableTrainingStats(reason string) dto.AIWindowStats {
	return dto.AIWindowStats{Available: false, Reason: reason}
}

func unavailablePoseStats(reason string) dto.AIPoseStats {
	return dto.AIPoseStats{
		Available:      false,
		Reason:         reason,
		RecentSessions: []dto.AIPoseSession{},
		ProblemTop3:    []string{},
	}
}

func unavailableCheckinStats(reason string) dto.AICheckinStats {
	return dto.AICheckinStats{Available: false, Reason: reason}
}

func unavailableAdoptedPlans(reason string) dto.AIAdoptedPlans {
	return dto.AIAdoptedPlans{Available: false, Reason: reason}
}

func (s *Service) applyPoseStats(ctx context.Context, userID uint64, snapshot *dto.AIContext) {
	if s.poses == nil {
		return
	}
	stats, err := s.poses(ctx, userID)
	if err != nil {
		s.log.Warn("load pose stats failed", "user_id", userID, "error", apperr.LogValue(err))
		snapshot.PoseStats = unavailablePoseStats("POSE_SUMMARY_UNAVAILABLE")
		return
	}
	if stats == nil {
		snapshot.PoseStats = unavailablePoseStats("POSE_SUMMARY_UNAVAILABLE")
		return
	}
	if stats.RecentSessions == nil {
		stats.RecentSessions = []dto.AIPoseSession{}
	}
	if stats.ProblemTop3 == nil {
		stats.ProblemTop3 = []string{}
	}
	snapshot.PoseStats = *stats
}
