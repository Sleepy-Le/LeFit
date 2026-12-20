package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/plan/dto"
	"lefit/backend/internal/plan/model"
	"lefit/backend/internal/plan/repository"
	profilemodel "lefit/backend/internal/profile/model"
	profilerepo "lefit/backend/internal/profile/repository"
)

type fakeRepo struct {
	plans  map[string]*model.Plan
	nextID uint64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{plans: make(map[string]*model.Plan), nextID: 1}
}

func (f *fakeRepo) Create(_ context.Context, plan *model.Plan) error {
	if _, exists := f.plans[plan.AssistantMessageID]; exists {
		return nil
	}
	plan.ID = f.nextID
	f.nextID++
	clone := *plan
	f.plans[plan.AssistantMessageID] = &clone
	return nil
}

func (f *fakeRepo) FindByAssistantMessage(_ context.Context, userID uint64, assistantMessageID string) (*model.Plan, error) {
	plan, ok := f.plans[assistantMessageID]
	if !ok || plan.UserID != userID {
		return nil, repository.ErrPlanNotFound
	}
	clone := *plan
	return &clone, nil
}

func (f *fakeRepo) FindByID(_ context.Context, userID, id uint64) (*model.Plan, error) {
	for _, plan := range f.plans {
		if plan.ID == id && plan.UserID == userID {
			clone := *plan
			return &clone, nil
		}
	}
	return nil, repository.ErrPlanNotFound
}

func (f *fakeRepo) List(_ context.Context, userID uint64, status *string, _, _ int) ([]model.Plan, int64, error) {
	items := make([]model.Plan, 0)
	for _, plan := range f.plans {
		if plan.UserID != userID {
			continue
		}
		if status != nil && plan.Status != *status {
			continue
		}
		items = append(items, *plan)
	}
	return items, int64(len(items)), nil
}

func (f *fakeRepo) Adopt(_ context.Context, userID, id uint64, now time.Time) (*model.Plan, error) {
	plan, err := f.FindByID(context.Background(), userID, id)
	if err != nil {
		return nil, err
	}
	stored := f.plans[plan.AssistantMessageID]
	stored.Status = model.StatusAdopted
	stored.AdoptedAt = &now
	clone := *stored
	return &clone, nil
}

func (f *fakeRepo) AdoptedSummary(_ context.Context, userID uint64, since time.Time) (*repository.Summary, error) {
	summary := &repository.Summary{}
	for _, plan := range f.plans {
		if plan.UserID != userID || plan.Status != model.StatusAdopted || plan.AdoptedAt == nil {
			continue
		}
		if plan.AdoptedAt.Before(since) {
			continue
		}
		summary.Count++
		summary.PlannedSessions += plan.PlannedSessions
		summary.PlannedSets += plan.PlannedSets
		if summary.Latest == nil || plan.AdoptedAt.After(*summary.Latest.AdoptedAt) {
			clone := *plan
			summary.Latest = &clone
		}
	}
	return summary, nil
}

type fakeProfiles struct {
	profile *profilemodel.Profile
	err     error
}

func (f *fakeProfiles) GetProfile(context.Context, uint64) (*profilemodel.Profile, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.profile, nil
}

func validPayload() []byte {
	return []byte(`{
		"schema_version": "1.0",
		"cycle_weeks": 4,
		"split_type": "上下肢",
		"days": [
			{"day_index": 1, "focus": "下肢", "exercises": [{"name": "深蹲", "sets": 3}]},
			{"day_index": 2, "focus": "上肢", "exercises": [{"name": "俯卧撑", "sets": 4}]}
		],
		"rule_version": "contra-v1"
	}`)
}

func newTestService(repo *fakeRepo) *Service {
	return New(repo, &fakeProfiles{profile: &profilemodel.Profile{
		UserID:             1,
		Goal:               "fat_loss",
		ExperienceLevel:    "beginner",
		WeeklyTrainingDays: 3,
		SessionDurationMin: 45,
	}}, nil)
}

func TestCreateFromStructuredPersistsDerivedCountsAndIsIdempotent(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)

	id, err := svc.CreateFromStructured(context.Background(), 1, "assistant-1", validPayload())
	require.NoError(t, err)
	require.Equal(t, uint64(1), id)

	plan := repo.plans["assistant-1"]
	require.Equal(t, 2, plan.PlannedSessions)
	require.Equal(t, 7, plan.PlannedSets)
	require.Equal(t, "fat_loss", plan.Goal)
	require.Equal(t, "contra-v1", *plan.RuleVersion)
	require.Equal(t, model.StatusGenerated, plan.Status)

	second, err := svc.CreateFromStructured(context.Background(), 1, "assistant-1", validPayload())
	require.NoError(t, err)
	require.Equal(t, id, second)
	require.Len(t, repo.plans, 1)
}

func TestCreateFromStructuredRejectsInvalidSchema(t *testing.T) {
	svc := newTestService(newFakeRepo())

	_, err := svc.CreateFromStructured(
		context.Background(), 1, "assistant-1",
		[]byte(`{"schema_version":"2.0"}`),
	)

	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperr.ErrAIInvalidOutput.Code, appErr.Code)
}

func TestCreateFromStructuredRequiresCompletedProfile(t *testing.T) {
	svc := New(newFakeRepo(), &fakeProfiles{err: profilerepo.ErrProfileNotFound}, nil)

	_, err := svc.CreateFromStructured(context.Background(), 1, "assistant-1", validPayload())

	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperr.ErrProfileNotCompleted.Code, appErr.Code)
}

func TestAdoptIsIdempotentAndHidesOtherUsersPlan(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	id, err := svc.CreateFromStructured(context.Background(), 1, "assistant-1", validPayload())
	require.NoError(t, err)

	first, err := svc.Adopt(context.Background(), 1, id)
	require.NoError(t, err)
	require.Equal(t, model.StatusAdopted, first.Status)
	require.NotNil(t, first.AdoptedAt)

	second, err := svc.Adopt(context.Background(), 1, id)
	require.NoError(t, err)
	require.Equal(t, model.StatusAdopted, second.Status)

	_, err = svc.Adopt(context.Background(), 2, id)
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, apperr.ErrTrainingPlanNotFound.Code, appErr.Code)
}

func TestTrainingSummaryReportsAdoptedPlansButNoActualTraining(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo)
	id, err := svc.CreateFromStructured(context.Background(), 1, "assistant-1", validPayload())
	require.NoError(t, err)
	_, err = svc.Adopt(context.Background(), 1, id)
	require.NoError(t, err)

	summary, err := svc.TrainingSummary(context.Background(), 1)

	require.NoError(t, err)
	require.False(t, summary.ActualTraining.Available)
	require.Equal(t, "NO_TRAINING_RECORDS", summary.ActualTraining.Reason)
	require.Nil(t, summary.ActualTraining.Sessions)
	require.Equal(t, 1, summary.Adopted.Count)
	require.Equal(t, 2, summary.Adopted.PlannedSessions)
	require.Equal(t, 7, summary.Adopted.PlannedSets)
	require.NotNil(t, summary.Adopted.Latest)
	svc.WithActualTraining(func(_ context.Context, uid uint64) (dto.ActualTrainingView, error) {
		require.Equal(t, uint64(1), uid)
		sessions, sets := 1, 3
		return dto.ActualTrainingView{Available: true, Sessions: &sessions, TotalSets: &sets}, nil
	})
	summary, err = svc.TrainingSummary(context.Background(), 1)
	require.NoError(t, err)
	require.True(t, summary.ActualTraining.Available)
	require.Equal(t, 3, *summary.ActualTraining.TotalSets)
	require.Equal(t, 7, summary.Adopted.PlannedSets)
	require.Equal(t, id, summary.Adopted.Latest.PlanID)
}
