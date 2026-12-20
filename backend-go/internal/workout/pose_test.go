package workout

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/pose"
	"lefit/backend/internal/pose/dto"
	"lefit/backend/internal/pose/handler"
	"lefit/backend/internal/pose/repository"
	"lefit/backend/internal/pose/service"
)

type timeoutAI struct{ attempted bool }

func (*timeoutAI) SearchKnowledge(context.Context, ai.KnowledgeSearchRequest) (*ai.KnowledgeSearchResult, error) {
	return &ai.KnowledgeSearchResult{}, nil
}
func (a *timeoutAI) GeneratePoseComment(ctx context.Context, _ ai.PoseCommentRequest) (*ai.PoseCommentResult, error) {
	_, a.attempted = ctx.Deadline()
	return nil, context.DeadlineExceeded
}

func poseSample(t *testing.T) (*fixture, *service.Service, map[string]uint64) {
	f := sample(t)
	p := service.New(repository.New(f.db), nil)
	pose.RegisterRoutes(f.router.Group("/api/v1"), handler.New(p))
	ids := map[string]uint64{}
	for code, name := range map[string]string{"squat": "深蹲", "pushup": "俯卧撑", "plank": "平板支撑"} {
		require.NoError(t, f.db.Exec(`INSERT INTO exercises(name,aliases,primary_muscles,secondary_muscles,bodyweight,pattern,steps,source,pose_code,status)
 VALUES(?,JSON_ARRAY(),JSON_ARRAY('chest'),JSON_ARRAY(),true,'测试','验收','fixture',?,'published')
 ON DUPLICATE KEY UPDATE id=id`, name, code).Error)
		var id uint64
		require.NoError(t, f.db.Raw("SELECT id FROM exercises WHERE pose_code=? AND status='published' AND source='fixture'", code).Scan(&id).Error)
		require.Positive(t, id)
		ids[code] = id
	}
	return f, p, ids
}

func TestPoseImportMySQL(t *testing.T) {
	f, p, ids := poseSample(t)
	ctx := context.Background()
	w := f.call("POST", "", Start{Key: uuid.NewString()}, 200, false)
	path := fmt.Sprintf("/%d/actions", w.ID)
	w = f.call("POST", path, Command{Action: "add_move", ExerciseID: ptr(ids["squat"]), Version: w.Version}, 200, false)
	m := w.Moves[0]
	target := m.Sets[0].ID
	req := dto.CreateSessionRequest{ActionType: "squat", ViewAngle: "front", WorkoutID: &w.ID, MoveID: &m.ID}
	_, err := p.CreateSession(ctx, f.other, req)
	require.Error(t, err)
	req.ActionType = "pushup"
	_, err = p.CreateSession(ctx, f.uid, req)
	require.Error(t, err)
	req.ActionType = "squat"
	session, err := p.CreateSession(ctx, f.uid, req)
	require.NoError(t, err)
	for i := 0; i < 2; i++ {
		batch := dto.ReportEventsRequest{Seq: i + 1, SetIndex: i, Reps: []dto.RepEventInput{{RepIndex: 1, MinAngle: 90, DurationMS: 1000}, {RepIndex: 2, HitHigh: true, IssueCodes: []string{"knee_valgus"}, MinAngle: 90, DurationMS: 1200}}, Issues: []dto.IssueEventInput{{Code: "knee_valgus", Severity: "high", RepIndex: ptr(2), DurationFrames: 5}}}
		_, err = p.ReportEvents(ctx, f.uid, session.ID, batch)
		require.NoError(t, err)
		retry, err := p.ReportEvents(ctx, f.uid, session.ID, batch)
		require.NoError(t, err)
		require.True(t, retry.Duplicate)
		batch.Abandoned = 1
		_, err = p.ReportEvents(ctx, f.uid, session.ID, batch)
		require.Error(t, err)
	}
	client := &timeoutAI{}
	p.WithAIClient(client).WithProfileProvider(f.profile)
	report, err := p.Finish(ctx, f.uid, session.ID)
	require.NoError(t, err)
	require.True(t, client.attempted)
	require.Nil(t, report.AIComment)
	require.NotNil(t, report.QualityScore)
	require.Equal(t, 2, report.ValidReps)
	require.Equal(t, 1, report.Sets[0].ValidReps)
	require.Len(t, report.RepEvents, 4)
	require.Len(t, report.IssueEvents, 2)
	_, err = p.GetReport(ctx, f.other, report.ID)
	require.Error(t, err)
	w = f.call("POST", path, Command{Action: "save", Version: w.Version, MoveID: m.ID, SetID: target, Actual: &Actual{Status: "completed", WeightKg: ptr(15.0), Reps: ptr(9)}}, 200, false)
	cmd := Command{Action: "import_pose", Version: w.Version, MoveID: m.ID, PoseSessionID: session.ID, Imports: []PoseImport{
		{Mode: "append", SetIndex: ptr(1), Reps: ptr(1)},
		{Mode: "fill", SetIndex: ptr(0), SetID: target, Reps: ptr(2)},
	}}
	f.call("POST", path, cmd, 404, true)
	f.call("POST", path, cmd, 409, false)
	unchanged, err := f.svc.Get(ctx, f.uid, w.ID)
	require.NoError(t, err)
	require.Len(t, unchanged.Moves[0].Sets, 1)
	require.Equal(t, 9, *unchanged.Moves[0].Sets[0].Reps)
	cmd.Imports[1].Mode = "merge"
	other, err := p.CreateSession(ctx, f.other, dto.CreateSessionRequest{ActionType: "squat", ViewAngle: "front"})
	require.NoError(t, err)
	cmd.PoseSessionID = other.ID
	f.call("POST", path, cmd, 404, false)
	cmd.PoseSessionID = session.ID
	cmd.Imports[0].SetIndex = ptr(5)
	f.call("POST", path, cmd, 400, false)
	cmd.Imports[0].SetIndex = ptr(1)
	w = f.call("POST", path, cmd, 200, false)
	require.Equal(t, w.Version, f.call("POST", path, cmd, 200, false).Version)
	require.Equal(t, 30., *w.VolumeKg)
	require.Nil(t, w.Moves[0].Sets[1].WeightKg)
	cmd.Version = w.Version
	f.call("POST", path, cmd, 409, false)
	w = f.call("POST", path, Command{Action: "finish", Version: w.Version}, 200, false)
	day, err := f.svc.Overview(ctx, f.uid, w.TrainingDate)
	require.NoError(t, err)
	require.Len(t, day.Items, 1)
	require.Equal(t, 2, day.Items[0].CompletedSets)
	summary, err := f.svc.ActualTraining(ctx, f.uid)
	require.NoError(t, err)
	require.Equal(t, 1, *summary.Sessions)
	require.Equal(t, 2, *summary.TotalSets)
}

func TestPosePlankAndDegradationMySQL(t *testing.T) {
	f, p, ids := poseSample(t)
	ctx := context.Background()
	w := f.call("POST", "", Start{Key: uuid.NewString()}, 200, false)
	path := fmt.Sprintf("/%d/actions", w.ID)
	w = f.call("POST", path, Command{Action: "add_move", ExerciseID: ptr(ids["plank"]), Version: w.Version}, 200, false)
	m := w.Moves[0]
	cmd := Command{Action: "import_pose", Version: w.Version, MoveID: m.ID, Imports: []PoseImport{{Mode: "fill", SetID: m.Sets[0].ID, SetIndex: ptr(0), DurationSeconds: ptr(13)}}}
	for i, seq := range []int{2, 1, 1} {
		s, err := p.CreateSession(ctx, f.uid, dto.CreateSessionRequest{ActionType: "plank", ViewAngle: "side", WorkoutID: &w.ID, MoveID: &m.ID})
		require.NoError(t, err)
		_, err = p.ReportEvents(ctx, f.uid, s.ID, dto.ReportEventsRequest{Seq: seq, ValidDurationMS: 12800})
		require.NoError(t, err)
		r, err := p.Finish(ctx, f.uid, s.ID)
		require.NoError(t, err)
		cmd.PoseSessionID = s.ID
		switch i {
		case 0:
			require.Nil(t, r.QualityScore)
			require.Equal(t, "degraded", r.DataStatus)
			f.call("POST", path, cmd, 409, false)
			stats, err := p.AIPoseStats(ctx, f.uid)
			require.NoError(t, err)
			require.False(t, stats.Available)
		case 1:
			require.Empty(t, r.Trend)
		case 2:
			require.Len(t, r.Trend, 1)
		}
	}
	cmd.Imports[0].Reps = ptr(13)
	f.call("POST", path, cmd, 400, false)
	cmd.Imports[0].Reps = nil
	w = f.call("POST", path, cmd, 200, false)
	require.Equal(t, 13, *w.Moves[0].Sets[0].DurationSeconds)
	require.Nil(t, w.Moves[0].Sets[0].Reps)
	require.Nil(t, w.VolumeKg)
	s, err := p.CreateSession(ctx, f.uid, dto.CreateSessionRequest{ActionType: "pushup", ViewAngle: "side"})
	require.NoError(t, err)
	_, err = p.ReportEvents(ctx, f.uid, s.ID, dto.ReportEventsRequest{Seq: 1, Issues: []dto.IssueEventInput{{Code: "flare_elbow", Severity: "low"}}})
	require.Error(t, err)
}

// Opt in only. The synthetic principal and server live for this test process.
func TestPoseDesktop(t *testing.T) {
	if os.Getenv("LEFIT_POSE_DESKTOP") != "1" {
		t.Skip("set LEFIT_POSE_DESKTOP=1 with Playwright Chromium installed")
	}
	f, _, _ := poseSample(t)
	server := httptest.NewServer(f.router)
	defer server.Close()
	cmd := exec.Command("node", "scripts/pose-desktop.cjs", server.URL)
	cmd.Dir = "../../../frontend"
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	require.NoError(t, cmd.Run())
}
