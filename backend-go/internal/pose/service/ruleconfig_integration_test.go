package service

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"lefit/backend/internal/common/apperr"
	"lefit/backend/internal/pose/dto"
	"lefit/backend/internal/pose/model"
	"lefit/backend/internal/pose/repository"
)

func TestSeededRuleConfigsValidate(t *testing.T) {
	dsn := os.Getenv("LEFIT_DATABASE_DSN")
	if dsn == "" {
		t.Skip("LEFIT_DATABASE_DSN is not set")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	var configs []model.RuleConfig
	require.NoError(t, db.
		Where("status = ?", model.RuleStatusPublished).
		Order("action_type ASC").
		Find(&configs).Error)
	require.Len(t, configs, 3)
	for i := range configs {
		payload, err := parseRuleConfig(configs[i].ConfigJSON)
		require.NoError(t, err, configs[i].Version)
		require.NoError(t, validateRuleConfig(payload, configs[i].Version), configs[i].Version)
	}
}

func TestRealSessionEventsAndFinish(t *testing.T) {
	dsn := os.Getenv("LEFIT_DATABASE_DSN")
	if dsn == "" {
		t.Skip("LEFIT_DATABASE_DSN is not set")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	var userID uint64
	require.NoError(t, db.Table("users").Select("id").Order("id ASC").Limit(1).Scan(&userID).Error)
	if userID == 0 {
		t.Skip("no user in database")
	}
	repo := repository.New(db)
	var invalidated []uint64
	svc := New(repo, nil).WithInvalidator(func(_ context.Context, id uint64) {
		invalidated = append(invalidated, id)
	})
	ctx := context.Background()
	session, err := svc.CreateSession(ctx, userID, dto.CreateSessionRequest{
		ActionType: model.ActionSquat,
		ViewAngle:  model.ViewFront,
	})
	require.NoError(t, err)
	defer func() {
		_ = db.Exec("DELETE FROM pose_sessions WHERE id = ?", session.ID).Error
	}()

	event := dto.ReportEventsRequest{
		Seq:      1,
		SetIndex: 0,
		Reps: []dto.RepEventInput{{
			RepIndex:   1,
			MinAngle:   90,
			DurationMS: 1200,
			HitHigh:    false,
			IssueCodes: []string{},
		}},
		ValidDurationMS: 1200,
	}
	first, err := svc.ReportEvents(ctx, userID, session.ID, event)
	require.NoError(t, err)
	require.True(t, first.Accepted)
	require.False(t, first.Duplicate)
	duplicate, err := svc.ReportEvents(ctx, userID, session.ID, event)
	require.NoError(t, err)
	require.True(t, duplicate.Duplicate)

	report, err := svc.Finish(ctx, userID, session.ID)
	require.NoError(t, err)
	require.NotNil(t, report.QualityScore)
	require.InDelta(t, 100, *report.QualityScore, 0.001)
	require.Equal(t, model.DataStatusComplete, report.DataStatus)
	require.Equal(t, 1, report.TotalReps)

	again, err := svc.Finish(ctx, userID, session.ID)
	require.NoError(t, err)
	require.Equal(t, report.ID, again.ID)
	require.Equal(t, []uint64{userID}, invalidated)

	_, err = svc.ReportEvents(ctx, userID, session.ID, dto.ReportEventsRequest{
		Seq:             2,
		SetIndex:        0,
		ValidDurationMS: 100,
	})
	var appErr *apperr.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "POSE_SESSION_NOT_ACTIVE", appErr.Key)
}

func TestRealSessionExpiryCreatesDegradedReport(t *testing.T) {
	dsn := os.Getenv("LEFIT_DATABASE_DSN")
	if dsn == "" {
		t.Skip("LEFIT_DATABASE_DSN is not set")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	var userID uint64
	require.NoError(t, db.Table("users").Select("id").Order("id ASC").Limit(1).Scan(&userID).Error)
	if userID == 0 {
		t.Skip("no user in database")
	}
	repo := repository.New(db)
	svc := New(repo, nil)
	ctx := context.Background()
	session, err := svc.CreateSession(ctx, userID, dto.CreateSessionRequest{
		ActionType: model.ActionSquat,
		ViewAngle:  model.ViewFront,
	})
	require.NoError(t, err)
	defer func() {
		_ = db.Exec("DELETE FROM pose_sessions WHERE id = ?", session.ID).Error
	}()
	require.NoError(t, db.Exec(
		"UPDATE pose_sessions SET started_at = ? WHERE id = ?",
		time.Now().Add(-61*time.Minute),
		session.ID,
	).Error)
	stale, err := repo.StaleActiveSessions(ctx, time.Now().Add(-60*time.Minute), 10)
	require.NoError(t, err)
	require.NotEmpty(t, stale)
	configModel, err := repo.GetRuleConfigByVersion(ctx, session.ActionType, session.RuleVersion)
	require.NoError(t, err)
	config, err := parseRuleConfig(configModel.ConfigJSON)
	require.NoError(t, err)
	require.NoError(t, repo.ExpireSession(
		ctx,
		session.ID,
		time.Now(),
		func(input repository.FinishInput) (repository.FinishOutput, error) {
			return buildFinish(input, config)
		},
	))
	expired, err := repo.GetSession(ctx, userID, session.ID)
	require.NoError(t, err)
	require.Equal(t, model.SessionStatusExpired, expired.Status)
	require.Equal(t, model.DataStatusDegraded, expired.DataStatus)
	require.Nil(t, expired.QualityScore)
	var report model.Report
	require.NoError(t, db.Where("session_id = ?", session.ID).First(&report).Error)
	require.Equal(t, model.DataStatusDegraded, report.DataStatus)
}

func TestRealFinishAfterMaxDurationIsExpired(t *testing.T) {
	dsn := os.Getenv("LEFIT_DATABASE_DSN")
	if dsn == "" {
		t.Skip("LEFIT_DATABASE_DSN is not set")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	var userID uint64
	require.NoError(t, db.Table("users").Select("id").Order("id ASC").Limit(1).Scan(&userID).Error)
	if userID == 0 {
		t.Skip("no user in database")
	}
	repo := repository.New(db)
	svc := New(repo, nil)
	ctx := context.Background()
	session, err := svc.CreateSession(ctx, userID, dto.CreateSessionRequest{
		ActionType: model.ActionSquat,
		ViewAngle:  model.ViewFront,
	})
	require.NoError(t, err)
	defer func() {
		_ = db.Exec("DELETE FROM pose_sessions WHERE id = ?", session.ID).Error
	}()
	require.NoError(t, db.Exec(
		"UPDATE pose_sessions SET started_at = ? WHERE id = ?",
		time.Now().Add(-61*time.Minute),
		session.ID,
	).Error)
	report, err := svc.Finish(ctx, userID, session.ID)
	require.NoError(t, err)
	require.Equal(t, model.DataStatusDegraded, report.DataStatus)
	require.Nil(t, report.QualityScore)
	expired, err := repo.GetSession(ctx, userID, session.ID)
	require.NoError(t, err)
	require.Equal(t, model.SessionStatusExpired, expired.Status)
}
