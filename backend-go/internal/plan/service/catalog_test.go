package service

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/stretchr/testify/require"
	"lefit/backend/internal/equipment/model"
	"testing"
)

type catalogStub struct{ items []model.Exercise }

func (c *catalogStub) Exercises(context.Context, bool) ([]model.Exercise, error) { return c.items, nil }

func TestCatalogSnapshots(t *testing.T) {
	catalog := &catalogStub{[]model.Exercise{
		{ID: 10, ExerciseFields: model.ExerciseFields{Name: "深蹲", Aliases: []string{"蹲", "徒手蹲"}}},
		{ID: 20, ExerciseFields: model.ExerciseFields{Name: "半蹲", Aliases: []string{"蹲", "深蹲"}}},
	}}
	repo := newFakeRepo()
	s := newTestService(repo).WithCatalog(catalog)
	ctx := context.Background()
	id, err := s.CreateFromStructured(ctx, 1, "first", validPayload())
	require.NoError(t, err)
	snapshot := repo.plans["first"].PlanJSON
	require.Contains(t, snapshot, `"exercise_id":10`)
	require.Contains(t, snapshot, "俯卧撑")
	legacy := []byte(`{"days":[{"exercises":[{"name":"蹲"},{"name":"徒手蹲","equipment_id":42},{"name":"我的未知动作"}]}]}`)
	require.JSONEq(t, `{"days":[{"exercises":[{"name":"蹲"},{"name":"徒手蹲","exercise_id":10,"equipment_id":42},{"name":"我的未知动作"}]}]}`, string(s.resolve(ctx, legacy, false)))
	catalog.items = nil
	result, err := s.Get(ctx, 1, id)
	require.NoError(t, err)
	require.True(t, json.Valid(result.PlanJSON))
	require.NotContains(t, string(result.PlanJSON), "exercise_id")
	require.Contains(t, string(result.PlanJSON), "深蹲")
	require.Equal(t, snapshot, repo.plans["first"].PlanJSON)
}

func TestExerciseIDValidation(t *testing.T) {
	for _, bad := range []string{"0", "-1", "true", "1.3", "9007199254740992"} {
		_, err := parseAndValidate(bytes.Replace(validPayload(), []byte(`"sets": 3`), []byte(`"sets":3,"exercise_id":`+bad), 1))
		require.Error(t, err)
	}
}
