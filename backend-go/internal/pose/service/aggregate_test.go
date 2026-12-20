package service

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"lefit/backend/internal/pose/dto"
	"lefit/backend/internal/pose/model"
	"lefit/backend/internal/pose/repository"
)

func TestBuildFinishSquatQualityBreakdown(t *testing.T) {
	started := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	ended := started.Add(10 * time.Minute)
	input := repository.FinishInput{
		Session: &model.Session{
			ActionType:  model.ActionSquat,
			ViewAngle:   model.ViewFront,
			RuleVersion: "squat-v1",
			StartedAt:   started,
			EndedAt:     &ended,
		},
		Batches: []model.EventBatch{{Seq: 1}, {Seq: 2}},
		Reps: []model.RepEvent{
			{SetIndex: 0, RepIndex: 1, MinAngle: 95, DurationMS: 1000, HitHigh: false},
			{SetIndex: 0, RepIndex: 2, MinAngle: 105, DurationMS: 1200, HitHigh: true},
		},
		Issues: []model.IssueEvent{
			{Code: "knee_valgus", Severity: model.SeverityHigh, DurationFrames: 4},
			{Code: "torso_lean", Severity: model.SeverityMedium, DurationFrames: 6},
			{Code: "shallow_depth", Severity: model.SeverityMedium, DurationFrames: 0},
		},
	}
	config := squatPayload()
	out, err := buildFinish(input, config)
	require.NoError(t, err)
	require.NotNil(t, out.Report)
	require.Equal(t, model.DataStatusComplete, out.DataStatus)
	require.Equal(t, 2, out.TotalReps)
	require.NotNil(t, out.QualityScore)
	require.InDelta(t, 64.4, *out.QualityScore, 0.001)
	require.Len(t, out.Sets, 1)
	require.Equal(t, 2, out.Sets[0].Reps)
	require.InDelta(t, 95, *out.Sets[0].MinAngle, 0.001)
	require.Equal(t, int64(2200), out.Sets[0].DurationMS)
	require.NotEmpty(t, out.Report.StatsJSON)
}

func TestBuildFinishPlankUsesPlannedDuration(t *testing.T) {
	started := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	ended := started.Add(time.Minute)
	planned := 60000
	input := repository.FinishInput{
		Session: &model.Session{
			ActionType:        model.ActionPlank,
			ViewAngle:         model.ViewSide,
			RuleVersion:       "plank-v1",
			StartedAt:         started,
			EndedAt:           &ended,
			PlannedDurationMS: &planned,
		},
		Batches: []model.EventBatch{{Seq: 1, SetIndex: 0, ValidDurationMS: 30000}},
		Issues: []model.IssueEvent{
			{Code: "hip_sag", Severity: model.SeverityHigh, DurationFrames: 20},
			{Code: "head_drop", Severity: model.SeverityLow, DurationFrames: 30},
			{Code: "instability", Severity: model.SeverityLow, DurationFrames: 30},
			{Code: "hip_pike", Severity: model.SeverityMedium, DurationFrames: 20},
		},
	}
	out, err := buildFinish(input, dto.RuleConfigPayload{})
	require.NoError(t, err)
	require.Equal(t, 0, out.TotalReps)
	require.Equal(t, int64(30000), out.ValidDurationMS)
	require.NotNil(t, out.QualityScore)
	require.InDelta(t, 63.2, *out.QualityScore, 0.001)
	var stats dto.ReportStats
	require.NoError(t, json.Unmarshal([]byte(out.Report.StatsJSON), &stats))
	require.NotNil(t, stats.ScoreBreakdown)
	require.InDelta(t, 0.5, *stats.ScoreBreakdown.ValidDurationRate, 0.001)
	require.Equal(t, 3, stats.ScoreBreakdown.PostureIssueCount)
}

func TestBuildFinishMarksSeqGapAsDegraded(t *testing.T) {
	started := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	ended := started.Add(time.Minute)
	input := repository.FinishInput{
		Session: &model.Session{
			ActionType:  model.ActionSquat,
			ViewAngle:   model.ViewFront,
			RuleVersion: "squat-v1",
			StartedAt:   started,
			EndedAt:     &ended,
		},
		Batches: []model.EventBatch{{Seq: 1}, {Seq: 3}},
		Reps:    []model.RepEvent{{SetIndex: 0, RepIndex: 1, MinAngle: 90, HitHigh: false}},
	}
	out, err := buildFinish(input, squatPayload())
	require.NoError(t, err)
	require.Equal(t, model.DataStatusDegraded, out.DataStatus)
	require.Nil(t, out.QualityScore)
	var stats dto.ReportStats
	require.NoError(t, json.Unmarshal([]byte(out.Report.StatsJSON), &stats))
	require.Nil(t, stats.QualityScore)
}

func TestBuildFinishNoRepsHasNoScore(t *testing.T) {
	started := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	ended := started.Add(time.Minute)
	input := repository.FinishInput{
		Session: &model.Session{
			ActionType:  model.ActionSquat,
			ViewAngle:   model.ViewFront,
			RuleVersion: "squat-v1",
			StartedAt:   started,
			EndedAt:     &ended,
		},
		Batches: []model.EventBatch{{Seq: 1}},
	}
	out, err := buildFinish(input, squatPayload())
	require.NoError(t, err)
	require.Nil(t, out.QualityScore)
}

func TestBuildFinishPlankZeroDenominatorHasNoScore(t *testing.T) {
	started := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	ended := started.Add(time.Minute)
	zero := 0
	input := repository.FinishInput{
		Session: &model.Session{
			ActionType:        model.ActionPlank,
			ViewAngle:         model.ViewSide,
			RuleVersion:       "plank-v1",
			StartedAt:         started,
			EndedAt:           &ended,
			PlannedDurationMS: &zero,
		},
		Batches: []model.EventBatch{{Seq: 1, SetIndex: 0, ValidDurationMS: 10000}},
	}
	out, err := buildFinish(input, dto.RuleConfigPayload{})
	require.NoError(t, err)
	require.Nil(t, out.QualityScore)
}

func TestIncompleteSetsAndRepsDoNotScore(t *testing.T) {
	for _, gap := range []struct{ set, rep int }{{0, 2}, {1, 1}} {
		out, err := buildFinish(repository.FinishInput{
			Session: &model.Session{ActionType: model.ActionSquat, ViewAngle: model.ViewFront},
			Batches: []model.EventBatch{{Seq: 1, SetIndex: gap.set}},
			Reps:    []model.RepEvent{{SetIndex: gap.set, RepIndex: gap.rep, DurationMS: 1200}},
		}, squatPayload())
		require.NoError(t, err)
		require.Nil(t, out.QualityScore)
		require.Contains(t, out.Report.StatsJSON, "gap_reason")
		require.Equal(t, model.DataStatusDegraded, out.DataStatus)
	}
}
