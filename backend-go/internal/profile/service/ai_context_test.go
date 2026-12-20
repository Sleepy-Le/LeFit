package service

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/profile/dto"
	"lefit/backend/internal/profile/model"
)

func TestAIContextMissingProfileIsExplicit(t *testing.T) {
	svc := New(&fakeRepo{}, nil)

	result, err := svc.AIContext(context.Background(), 9)

	require.NoError(t, err)
	require.False(t, result.ProfileCompleted)
	require.Contains(t, result.MissingFields, "profile")
	require.Contains(t, result.MissingFields, "experience_level")
	require.Contains(t, result.MissingFields, "goal")
	require.Contains(t, result.MissingFields, "weekly_training_days")
	require.Contains(t, result.MissingFields, "session_duration_min")
	require.Contains(t, result.MissingFields, "available_equipment")
	require.Nil(t, result.ExperienceLevel)
	require.Nil(t, result.Goal)
	require.Nil(t, result.WeeklyTrainingDays)
	require.Nil(t, result.SessionDurationMin)
	require.Nil(t, result.AvailableEquipmentIDs)
	require.Equal(t, model.InjuryUnconfirmed, result.InjuryStatus)
	require.Equal(t, "伤病状态尚未确认，不能默认健康", result.MedicalAdviceSummary)
	require.False(t, result.TrainingStats.Available)
	require.Nil(t, result.TrainingStats.Recent4WSessions)
	require.False(t, result.PoseStats.Available)
	require.Nil(t, result.PoseStats.AvgQualityScore)
	require.False(t, result.CheckinStats.Available)
	require.Nil(t, result.CheckinStats.Recent7DAvgCalories)
	require.NotNil(t, result.ActiveConditions)
	require.Empty(t, result.ActiveConditions)
}

func TestAIContextInjuryStatesAreDistinct(t *testing.T) {
	advice := "避免负重屈膝"
	restricted := `["深蹲"]`

	tests := []struct {
		name       string
		profile    *model.Profile
		conditions []model.Condition
		wantAdvice string
		wantActive int
	}{
		{
			name:       "confirmed none",
			profile:    profileWithInjury(model.InjuryNone),
			wantAdvice: "用户已确认无伤病或医生限制",
		},
		{
			name:       "unconfirmed",
			profile:    profileWithInjury(model.InjuryUnconfirmed),
			wantAdvice: "伤病状态尚未确认，不能默认健康",
		},
		{
			name:    "active without doctor advice",
			profile: profileWithInjury(model.InjuryHasConditions),
			conditions: []model.Condition{{
				ID: 1, UserID: 1, BodyPart: "膝", Description: "跑步后疼痛",
				Status: model.ConditionActive, RestrictedMovements: &restricted,
			}},
			wantAdvice: "用户未填写医生建议",
			wantActive: 1,
		},
		{
			name:    "active with doctor advice",
			profile: profileWithInjury(model.InjuryHasConditions),
			conditions: []model.Condition{{
				ID: 1, UserID: 1, BodyPart: "膝", Description: "跑步后疼痛",
				Status: model.ConditionActive, RestrictedMovements: &restricted,
				DoctorAdviceSummary: &advice,
			}},
			wantAdvice: "避免负重屈膝",
			wantActive: 1,
		},
		{
			name:    "recovered condition excluded",
			profile: profileWithInjury(model.InjuryNone),
			conditions: []model.Condition{{
				ID: 1, UserID: 1, BodyPart: "肩", Description: "已恢复",
				Status: model.ConditionRecovered,
			}},
			wantAdvice: "用户已确认无伤病或医生限制",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			svc := New(&fakeRepo{profile: test.profile, conditions: test.conditions}, nil)

			result, err := svc.AIContext(context.Background(), 1)

			require.NoError(t, err)
			require.Equal(t, test.wantAdvice, result.MedicalAdviceSummary)
			require.Len(t, result.ActiveConditions, test.wantActive)
			require.Equal(t, test.profile.InjuryStatus, result.InjuryStatus)
		})
	}
}

func TestAIContextContextVersionUsesLatestConditionUpdate(t *testing.T) {
	profileTime := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	conditionTime := time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)
	profile := profileWithInjury(model.InjuryHasConditions)
	profile.UpdatedAt = profileTime
	repo := &fakeRepo{
		profile: profile,
		conditions: []model.Condition{{
			ID: 1, UserID: 1, BodyPart: "膝", Description: "疼痛",
			Status: model.ConditionActive, UpdatedAt: conditionTime,
		}},
	}
	svc := New(repo, nil)

	result, err := svc.AIContext(context.Background(), 1)

	require.NoError(t, err)
	require.Equal(t, conditionTime.UnixMilli(), result.ContextVersion)
}

func TestAIContextIncludesAdoptedPlanSummary(t *testing.T) {
	svc := New(&fakeRepo{profile: newProfile()}, nil)
	adoptedAt := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	svc.WithAdoptedPlansProvider(func(context.Context, uint64) (dto.AIAdoptedPlans, error) {
		return dto.AIAdoptedPlans{
			Count:           1,
			PlannedSessions: 12,
			PlannedSets:     120,
			Latest: &dto.AIAdoptedPlan{
				PlanID:     7,
				Goal:       "fat_loss",
				CycleWeeks: 4,
				SplitType:  "上下肢",
				AdoptedAt:  &adoptedAt,
			},
		}, nil
	})

	result, err := svc.AIContext(context.Background(), 1)

	require.NoError(t, err)
	require.True(t, result.AdoptedPlans.Available)
	require.Equal(t, 1, result.AdoptedPlans.Count)
	require.Equal(t, 12, result.AdoptedPlans.PlannedSessions)
	require.Equal(t, 120, result.AdoptedPlans.PlannedSets)
	require.NotNil(t, result.AdoptedPlans.Latest)
	require.Equal(t, uint64(7), result.AdoptedPlans.Latest.PlanID)
}

func TestAIContextBudgetDropsStatsBeforeSafetyData(t *testing.T) {
	snapshot := &dto.AIContext{
		UserID:                1,
		ProfileCompleted:      true,
		MissingFields:         []string{},
		ExperienceLevel:       aiString("beginner"),
		Goal:                  aiString("fat_loss"),
		WeeklyTrainingDays:    aiInt(3),
		SessionDurationMin:    aiInt(45),
		AvailableEquipmentIDs: []uint64{1, 2},
		InjuryStatus:          model.InjuryHasConditions,
		ActiveConditions: []dto.AICondition{{
			BodyPart:            "膝",
			Description:         strings.Repeat("膝", 400),
			RestrictedMovements: []string{"深蹲"},
			DoctorAdviceSummary: aiString(strings.Repeat("避免负重", 300)),
		}},
		MedicalAdviceSummary: "避免负重屈膝",
		TrainingStats: dto.AIWindowStats{
			Available: true, Recent4WSessions: aiInt(12), Recent4WSets: aiInt(120),
		},
		PoseStats: dto.AIPoseStats{
			Available: true, ProblemTop3: []string{"膝内扣"}, AvgQualityScore: aiFloat(72.5),
		},
		CheckinStats: dto.AICheckinStats{
			Available: true, Recent7DAvgCalories: aiInt(1800), Recent7DCheckinDays: aiInt(5),
		},
		AdoptedPlans: dto.AIAdoptedPlans{
			Available: true, Count: 1, PlannedSessions: 12, PlannedSets: 120,
		},
	}

	result := fitAIContext(snapshot)

	require.LessOrEqual(t, result.SnapshotMeta.EstimatedTokens, snapshotTokenBudget)
	require.True(t, result.SnapshotMeta.Truncated)
	require.False(t, result.SnapshotMeta.OverBudget)
	require.NotEmpty(t, result.SnapshotMeta.DroppedFields)
	require.Equal(t, "training_stats", result.SnapshotMeta.DroppedFields[0])
	require.Contains(t, result.SnapshotMeta.DroppedFields, "active_conditions.text")
	require.False(t, result.TrainingStats.Available)
	require.False(t, result.CheckinStats.Available)
	require.False(t, result.PoseStats.Available)
	require.False(t, result.AdoptedPlans.Available)
	require.NotNil(t, result.Goal)
	require.Equal(t, "fat_loss", *result.Goal)
	require.Len(t, result.ActiveConditions, 1)
	require.Equal(t, []string{"深蹲"}, result.ActiveConditions[0].RestrictedMovements)
	require.LessOrEqual(t, utf8.RuneCountInString(result.ActiveConditions[0].Description), maxConditionTextRunes)
	require.NotNil(t, result.ActiveConditions[0].DoctorAdviceSummary)
	require.LessOrEqual(t, utf8.RuneCountInString(*result.ActiveConditions[0].DoctorAdviceSummary), maxConditionTextRunes)
}

func TestEstimateTokens(t *testing.T) {
	require.Equal(t, 1, estimateTokens("abcd"))
	require.Equal(t, 1, estimateTokens("ab"))
	require.Equal(t, 1, estimateTokens("中"))
	require.Equal(t, 2, estimateTokens("abcd中"))
	require.Equal(t, 0, estimateTokens(""))
}

func profileWithInjury(status string) *model.Profile {
	profile := newProfile()
	profile.InjuryStatus = status
	return profile
}

func aiString(value string) *string { return &value }

func aiInt(value int) *int { return &value }

func aiFloat(value float64) *float64 { return &value }

func TestAIContextIncludesPoseStatsWhenAvailable(t *testing.T) {
	score := 86.5
	svc := New(&fakeRepo{}, nil).WithPoseStatsProvider(func(
		context.Context,
		uint64,
	) (*dto.AIPoseStats, error) {
		return &dto.AIPoseStats{
			Available: true,
			RecentSessions: []dto.AIPoseSession{{
				SessionID:    3,
				Date:         "2026-12-04",
				QualityScore: &score,
				Problems:     []string{"knee_valgus"},
			}},
			ProblemTop3:     []string{"knee_valgus"},
			AvgQualityScore: &score,
		}, nil
	})
	result, err := svc.AIContext(context.Background(), 9)
	require.NoError(t, err)
	require.True(t, result.PoseStats.Available)
	require.Len(t, result.PoseStats.RecentSessions, 1)
	require.Equal(t, []string{"knee_valgus"}, result.PoseStats.ProblemTop3)
	require.InDelta(t, 86.5, *result.PoseStats.AvgQualityScore, 0.001)
}
