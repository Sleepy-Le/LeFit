package service

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/platform/cache"
	redisclient "lefit/backend/internal/platform/redis"
	"lefit/backend/internal/profile/dto"
	"lefit/backend/internal/profile/model"
	"lefit/backend/internal/profile/repository"
)

type fakeRepo struct {
	profile            *model.Profile
	metrics            []model.BodyMetric
	conditions         []model.Condition
	activeCount        int64
	updateConditionErr error
	savedMetric        *model.BodyMetric
	getProfileCalls    int
}

func (f *fakeRepo) GetProfile(context.Context, uint64) (*model.Profile, error) {
	f.getProfileCalls++
	if f.profile == nil {
		return nil, repository.ErrProfileNotFound
	}
	return f.profile, nil
}

func (f *fakeRepo) SaveProfile(_ context.Context, profile *model.Profile) error {
	profile.InjuryStatus = model.InjuryUnconfirmed
	f.profile = profile
	return nil
}

func (f *fakeRepo) UpdateInjuryStatus(_ context.Context, _ uint64, status string) error {
	if f.profile == nil {
		return repository.ErrProfileNotFound
	}
	f.profile.InjuryStatus = status
	return nil
}

func (f *fakeRepo) AppendMetric(_ context.Context, metric *model.BodyMetric, _, _ *float64) error {
	if f.profile == nil {
		return repository.ErrProfileNotFound
	}
	metric.ID = uint64(len(f.metrics) + 1)
	f.metrics = append(f.metrics, *metric)
	f.savedMetric = metric
	return nil
}

func (f *fakeRepo) ListMetrics(_ context.Context, _ uint64, _, _ *time.Time, _, _ int) ([]model.BodyMetric, int64, error) {
	return f.metrics, int64(len(f.metrics)), nil
}

func (f *fakeRepo) ListConditions(context.Context, uint64) ([]model.Condition, error) {
	return f.conditions, nil
}

func (f *fakeRepo) CountActiveConditions(context.Context, uint64) (int64, error) {
	return f.activeCount, nil
}

func (f *fakeRepo) CreateCondition(_ context.Context, condition *model.Condition) error {
	if f.profile == nil {
		return repository.ErrProfileNotFound
	}
	condition.ID = uint64(len(f.conditions) + 1)
	f.conditions = append(f.conditions, *condition)
	f.profile.InjuryStatus = model.InjuryHasConditions
	return nil
}

func (f *fakeRepo) UpdateCondition(_ context.Context, condition *model.Condition) error {
	if f.updateConditionErr != nil {
		return f.updateConditionErr
	}
	condition.UpdatedAt = time.Now()
	return nil
}

func newProfile() *model.Profile {
	return &model.Profile{
		UserID:          1,
		Gender:          "male",
		BirthYear:       1995,
		HeightCm:        180,
		CurrentWeightKg: 80,
		ExperienceLevel: "beginner",
		Goal:            "fat_loss",
		InjuryStatus:    model.InjuryUnconfirmed,
	}
}

func TestGetProfileWithoutRowReturnsEmptyEnvelope(t *testing.T) {
	svc := New(&fakeRepo{}, nil)

	result, err := svc.GetProfile(context.Background(), 1)

	require.NoError(t, err)
	require.Nil(t, result.Profile)
	require.False(t, result.OnboardingCompleted)
}

func TestSaveProfileOnboardingStartsUnconfirmed(t *testing.T) {
	repo := &fakeRepo{}
	svc := New(repo, nil)

	result, err := svc.SaveProfile(context.Background(), 1, dto.ProfileRequest{
		Gender:             "male",
		BirthYear:          1995,
		HeightCm:           180,
		CurrentWeightKg:    80,
		ExperienceLevel:    "beginner",
		Goal:               "fat_loss",
		WeeklyTrainingDays: 3,
		SessionDurationMin: 60,
	})

	require.NoError(t, err)
	require.Equal(t, model.InjuryUnconfirmed, result.InjuryStatus)
	require.Equal(t, []uint64{}, result.AvailableEquipment)
}

func TestSaveProfileRejectsFutureBirthYear(t *testing.T) {
	svc := New(&fakeRepo{}, nil)
	currentYear := time.Now().Year()

	_, err := svc.SaveProfile(context.Background(), 1, dto.ProfileRequest{
		Gender:             "male",
		BirthYear:          currentYear + 1,
		HeightCm:           180,
		CurrentWeightKg:    80,
		ExperienceLevel:    "beginner",
		Goal:               "fat_loss",
		WeeklyTrainingDays: 3,
		SessionDurationMin: 60,
	})

	requireAppErr(t, err, apperr.ErrInvalidInput)
}

func TestAppendMetricRequiresProfile(t *testing.T) {
	svc := New(&fakeRepo{}, nil)
	weight := 80.0

	_, err := svc.AppendMetric(context.Background(), 1, dto.MetricRequest{WeightKg: &weight})

	requireAppErr(t, err, apperr.ErrProfileNotCompleted)
}

func TestAppendMetricRejectsEmptyValues(t *testing.T) {
	svc := New(&fakeRepo{profile: newProfile()}, nil)

	_, err := svc.AppendMetric(context.Background(), 1, dto.MetricRequest{})

	requireAppErr(t, err, apperr.ErrInvalidInput)
}

func TestAppendMetricRejectsFutureRecordedAt(t *testing.T) {
	svc := New(&fakeRepo{profile: newProfile()}, nil)
	weight := 80.0
	future := time.Now().Add(24 * time.Hour)

	_, err := svc.AppendMetric(context.Background(), 1, dto.MetricRequest{
		WeightKg:   &weight,
		RecordedAt: &future,
	})

	requireAppErr(t, err, apperr.ErrInvalidInput)
}

func TestUpdateInjuryStatusRejectsNoneWithActiveConditions(t *testing.T) {
	svc := New(&fakeRepo{profile: newProfile(), activeCount: 1}, nil)

	_, err := svc.UpdateInjuryStatus(context.Background(), 1, dto.InjuryStatusRequest{Status: model.InjuryNone})

	requireAppErr(t, err, apperr.ErrInjuryStatusInvalid)
}

func TestUpdateConditionMapsMissingRowToConditionNotFound(t *testing.T) {
	svc := New(&fakeRepo{
		profile:            newProfile(),
		updateConditionErr: repository.ErrConditionNotFound,
	}, nil)

	_, err := svc.UpdateCondition(context.Background(), 1, 99, dto.ConditionRequest{
		BodyPart:    "knee",
		Description: "pain",
		Status:      model.ConditionActive,
	})

	requireAppErr(t, err, apperr.ErrConditionNotFound)
}

func TestListMetricsNormalizesPageSize(t *testing.T) {
	svc := New(&fakeRepo{profile: newProfile(), metrics: []model.BodyMetric{{ID: 1, UserID: 1}}}, nil)

	result, err := svc.ListMetrics(context.Background(), 1, 0, 500, nil, nil)

	require.NoError(t, err)
	require.Equal(t, 1, result.Page)
	require.Equal(t, 100, result.Size)
	require.Len(t, result.Items, 1)
}

func TestAIContextWithoutProfileReturnsUnconfirmed(t *testing.T) {
	svc := New(&fakeRepo{}, nil)

	result, err := svc.AIContext(context.Background(), 9)

	require.NoError(t, err)
	require.Equal(t, uint64(9), result.UserID)
	require.False(t, result.ProfileCompleted)
	require.Equal(t, model.InjuryUnconfirmed, result.InjuryStatus)
	require.NotNil(t, result.ActiveConditions)
	require.Empty(t, result.ActiveConditions)
	require.Nil(t, result.ExperienceLevel)
	require.Nil(t, result.Goal)
}

func TestAIContextIncludesOnlyActiveConditions(t *testing.T) {
	profile := newProfile()
	profile.InjuryStatus = model.InjuryHasConditions
	restricted := `["深蹲"]`
	advice := "避免负重屈膝"
	repo := &fakeRepo{
		profile: profile,
		conditions: []model.Condition{
			{
				ID: 1, UserID: 1, BodyPart: "膝", Description: "跑步后疼痛",
				Status: model.ConditionActive, RestrictedMovements: &restricted,
				DoctorAdviceSummary: &advice,
			},
			{
				ID: 2, UserID: 1, BodyPart: "肩", Description: "已恢复",
				Status: model.ConditionRecovered,
			},
		},
	}
	svc := New(repo, nil)

	result, err := svc.AIContext(context.Background(), 1)

	require.NoError(t, err)
	require.True(t, result.ProfileCompleted)
	require.NotNil(t, result.ExperienceLevel)
	require.Equal(t, "beginner", *result.ExperienceLevel)
	require.NotNil(t, result.Goal)
	require.Equal(t, "fat_loss", *result.Goal)
	require.Equal(t, model.InjuryHasConditions, result.InjuryStatus)
	require.Len(t, result.ActiveConditions, 1)
	require.Equal(t, "膝", result.ActiveConditions[0].BodyPart)
	require.Equal(t, []string{"深蹲"}, result.ActiveConditions[0].RestrictedMovements)
	require.NotNil(t, result.ActiveConditions[0].DoctorAdviceSummary)
	require.Equal(t, "避免负重屈膝", *result.ActiveConditions[0].DoctorAdviceSummary)
}

func TestCreateConditionRequiresProfile(t *testing.T) {
	svc := New(&fakeRepo{}, nil)

	_, err := svc.CreateCondition(context.Background(), 1, dto.ConditionRequest{
		BodyPart:    "knee",
		Description: "pain",
		Status:      model.ConditionActive,
	})

	requireAppErr(t, err, apperr.ErrProfileNotCompleted)
}

func TestCreateConditionMarksHasConditions(t *testing.T) {
	repo := &fakeRepo{profile: newProfile()}
	svc := New(repo, nil)

	result, err := svc.CreateCondition(context.Background(), 1, dto.ConditionRequest{
		BodyPart:            "knee",
		Description:         "pain",
		Status:              model.ConditionActive,
		RestrictedMovements: []string{"squat"},
	})

	require.NoError(t, err)
	require.Equal(t, []string{"squat"}, result.RestrictedMovements)
	require.Equal(t, model.InjuryHasConditions, repo.profile.InjuryStatus)
}

func TestSaveProfilePropagatesRepositoryError(t *testing.T) {
	svc := New(&fakeRepo{profile: newProfile()}, nil)
	svc.repo = &failingRepo{}

	_, err := svc.SaveProfile(context.Background(), 1, dto.ProfileRequest{
		Gender:             "male",
		BirthYear:          1995,
		HeightCm:           180,
		CurrentWeightKg:    80,
		ExperienceLevel:    "beginner",
		Goal:               "fat_loss",
		WeeklyTrainingDays: 3,
		SessionDurationMin: 60,
	})

	requireAppErr(t, err, apperr.ErrInternal)
	require.True(t, errors.Is(err, errBoom))
}

var errBoom = errors.New("boom")

type failingRepo struct{ fakeRepo }

func (failingRepo) SaveProfile(context.Context, *model.Profile) error { return errBoom }
func (failingRepo) GetProfile(context.Context, uint64) (*model.Profile, error) {
	return nil, errBoom
}

func TestAIContextCacheInvalidatedByProfileWrite(t *testing.T) {
	url := os.Getenv("LEFIT_REDIS_URL")
	if url == "" {
		t.Skip("LEFIT_REDIS_URL is not set")
	}
	client, err := redisclient.New(context.Background(), redisclient.Options{URL: url})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	cacheClient := cache.New(client)
	key := "lefit:cache:profile:ai-context:v1:9"
	t.Cleanup(func() { _ = cacheClient.Delete(context.Background(), key) })
	require.NoError(t, cacheClient.Delete(context.Background(), key))

	repo := &fakeRepo{profile: newProfile()}
	svc := New(repo, nil).WithCache(cacheClient, time.Minute)

	_, err = svc.AIContext(context.Background(), 9)
	require.NoError(t, err)
	_, err = svc.AIContext(context.Background(), 9)
	require.NoError(t, err)
	require.Equal(t, 1, repo.getProfileCalls)

	_, err = svc.UpdateInjuryStatus(context.Background(), 9, dto.InjuryStatusRequest{
		Status: model.InjuryNone,
	})
	require.NoError(t, err)

	_, err = svc.AIContext(context.Background(), 9)
	require.NoError(t, err)
	require.Equal(t, 3, repo.getProfileCalls)
}

func requireAppErr(t *testing.T, err error, target *apperr.Error) {
	t.Helper()
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, target.Code, appErr.Code)
	require.Equal(t, target.Key, appErr.Key)
}
