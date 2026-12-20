package workout

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"lefit/backend/internal/privacy"
	"log/slog"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"lefit/backend/internal/equipment"
	eh "lefit/backend/internal/equipment/handler"
	em "lefit/backend/internal/equipment/model"
	er "lefit/backend/internal/equipment/repository"
	es "lefit/backend/internal/equipment/service"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/plan"
	ph "lefit/backend/internal/plan/handler"
	pm "lefit/backend/internal/plan/model"
	pr "lefit/backend/internal/plan/repository"
	ps "lefit/backend/internal/plan/service"
	"lefit/backend/internal/platform/database"
	"lefit/backend/internal/profile"
	fh "lefit/backend/internal/profile/handler"
	fr "lefit/backend/internal/profile/repository"
	fs "lefit/backend/internal/profile/service"
)

type fixture struct {
	t               *testing.T
	db              *gorm.DB
	uid, pid, other uint64
	svc             *Service
	profile         *fs.Service
	router          *gin.Engine
	from, to        uint64
	invalidated     int
}

// Reusable isolated set of facts: legacy 4-set plan, two related catalog
// entries, an independent journal and a second identity without access.
func sample(t *testing.T) *fixture {
	t.Helper()
	dsn := os.Getenv("LEFIT_PHASE13_TEST_DSN")
	if dsn == "" {
		t.Skip("requires migrated lefit_phase13_test")
	}
	cfg, err := mysql.ParseDSN(dsn)
	require.NoError(t, err)
	require.Equal(t, "lefit_phase13_test", cfg.DBName)
	db, err := database.Open(context.Background(), database.Options{DSN: dsn, MaxOpenConns: 2, MaxIdleConns: 2})
	require.NoError(t, err)
	pool, _ := db.DB()
	t.Cleanup(func() { pool.Close() })
	f := &fixture{db: db, t: t}
	name := uuid.NewString()
	require.NoError(t, db.Exec("INSERT INTO users(username,email,password_hash) VALUES(?,?,?)", name, name+"@example.invalid", "!").Error)
	require.NoError(t, db.Raw("SELECT id FROM users WHERE username=?", name).Scan(&f.uid).Error)
	second := uuid.NewString()
	require.NoError(t, db.Exec("INSERT INTO users(username,email,password_hash) VALUES(?,?,?)", second, second+"@example.invalid", "!").Error)
	require.NoError(t, db.Raw("SELECT id FROM users WHERE username=?", second).Scan(&f.other).Error)
	profiles := fr.New(db)
	f.profile = fs.New(profiles, nil)
	cat := es.New(er.New(db), nil, nil, nil)
	plans := ps.New(pr.New(db), profiles, nil).WithCatalog(cat)
	f.svc = New(db, plans, func(ctx context.Context, uid uint64) { f.invalidated++; f.profile.InvalidateAIContext(ctx, uid) })
	f.profile.WithTrainingStatsProvider(f.svc.TrainingStats)
	plans.WithActualTraining(f.svc.ActualTraining)
	for i, x := range []string{"测试推举", "测试替代"} {
		ex, err := cat.SaveExercise(context.Background(), 0, em.ExerciseFields{Name: x + name[:8], PrimaryMuscles: []string{"chest"}, Pattern: "测试" + name[:8], Bodyweight: true, Steps: "验收步骤", Source: "测试样本", Status: "published"})
		require.NoError(t, err)
		if i == 0 {
			f.from = ex.ID
		} else {
			f.to = ex.ID
		}
	}
	now := time.Now()
	p := pm.Plan{UserID: f.uid, AssistantMessageID: name, Goal: "fat_loss", ExperienceLevel: "beginner", WeeklyTrainingDays: 2, SessionDurationMin: 30, CycleWeeks: 4, SplitType: "验收", PlannedSessions: 2, PlannedSets: 5, Status: "adopted", AdoptedAt: &now,
		PlanJSON: fmt.Sprintf(`{"schema_version":"1.0","cycle_weeks":4,"split_type":"验收","days":[{"day_index":2,"focus":"力量","exercises":[{"name":"旧版动作","sets":4,"reps":"8–12","rpe":7.5,"rest_seconds":60}]},{"day_index":5,"focus":"替代","exercises":[{"exercise_id":%d,"name":"测试推举%s","sets":1,"duration_seconds":30,"rest_seconds":10}]}]}`, f.from, name[:8])}
	require.NoError(t, db.Create(&p).Error)
	f.pid = p.ID
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.ErrorHandler(slog.Default()), func(c *gin.Context) {
		uid := f.uid
		if c.GetHeader("Authorization") == "Bearer second" {
			uid = f.other
		}
		if c.GetHeader("Authorization") == "Bearer other" {
			uid = f.other
			c.Set(middleware.ContextUserRoleKey, "ADMIN")
		} else {
			c.Set(middleware.ContextUserRoleKey, "USER")
		}
		c.Set(middleware.ContextUserIDKey, uid)
	})
	g := r.Group("/api/v1")
	if t.Name() == "TestCycleDesktop" {
		privacy.Register(g, db, nil)
	}
	Register(g, f.svc)
	plan.RegisterRoutes(g, ph.New(plans))
	equipment.RegisterUserRoutes(g, eh.New(cat))
	profile.RegisterRoutes(g, fh.New(f.profile))
	internal := r.Group("", middleware.InternalAuth("fixture"))
	plan.RegisterInternalRoutes(internal, plan.NewInternal(plans))
	profile.RegisterInternalRoutes(internal, profile.NewInternal(f.profile))
	f.router = r
	return f
}

func (f *fixture) call(method, path string, body any, status int, other bool) Workout {
	f.t.Helper()
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "/api/v1/workouts"+path, bytes.NewReader(raw))
	if other {
		r.Header.Set("Authorization", "Bearer other")
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, r)
	require.Equal(f.t, status, w.Code, w.Body.String())
	var out struct {
		Data      Workout
		RequestID string `json:"request_id"`
	}
	require.NoError(f.t, json.Unmarshal(w.Body.Bytes(), &out))
	require.NotEmpty(f.t, out.RequestID)
	return out.Data
}
func ptr[T any](x T) *T { return &x }

func TestWorkoutMySQL(t *testing.T) {
	f := sample(t)
	s := f.svc
	ctx := context.Background()
	now := time.Date(2026, 12, 15, 23, 59, 30, 0, shanghai)
	s.now = func() time.Time { return now }
	require.NoError(t, f.db.Exec("INSERT INTO journal_pages(user_id,journal_date,body,draft,mood,theme,version) VALUES(?,'2026-12-15','保留正文','','','',3)", f.uid).Error)
	summary, err := s.plans.TrainingSummary(ctx, f.uid)
	require.NoError(t, err)
	require.False(t, summary.ActualTraining.Available)
	require.Nil(t, summary.ActualTraining.TotalSets)
	require.Equal(t, 1, summary.Adopted.Count)
	profile, err := f.profile.AIContext(ctx, f.uid)
	require.NoError(t, err)
	require.False(t, profile.TrainingStats.Available)
	start := Start{uuid.NewString(), &f.pid, ptr(1), ptr(2)}
	f.call("POST", "", start, 404, true)
	f.call("POST", "", Start{uuid.NewString(), &f.pid, ptr(5), ptr(2)}, 400, false)
	f.call("POST", "", map[string]any{"key": uuid.NewString(), "user_id": f.uid}, 400, false)
	w := f.call("POST", "", start, 200, false)
	require.Equal(t, w.ID, f.call("POST", "", start, 200, false).ID)
	f.call("POST", "", Start{Key: uuid.NewString()}, 409, false)
	require.Len(t, w.Moves, 1)
	m := w.Moves[0]
	require.Nil(t, m.ExerciseID)
	require.Len(t, m.Sets, 4)
	require.Equal(t, "8–12", *m.Target.Reps)
	path := fmt.Sprintf("/%d", w.ID)
	action := path + "/actions"
	f.call("GET", path, nil, 404, true)
	f.call("GET", fmt.Sprintf("/moves/%d/history", m.ID), nil, 404, true)
	f.call("POST", action, Command{Version: 1, Action: "finish"}, 400, false)
	first := Command{Version: 1, Action: "save", MoveID: m.ID, SetID: m.Sets[0].ID, Actual: &Actual{Status: "completed", Reps: ptr(10), WeightKg: ptr(12.5)}}
	f.call("POST", action, first, 404, true)
	w = f.call("POST", action, first, 200, false)
	require.Equal(t, w.Version, f.call("POST", action, first, 200, false).Version)
	first.SetID = m.Sets[1].ID
	f.call("POST", action, first, 409, false)
	now = now.Add(10 * time.Second)
	w = f.call("POST", action, Command{Version: w.Version, Action: "pause"}, 200, false)
	now = now.Add(time.Minute)
	w = f.call("GET", path, nil, 200, false)
	require.Equal(t, "paused", w.Status)
	first.Version = w.Version
	f.call("POST", action, first, 409, false)
	w = f.call("POST", action, Command{Version: w.Version, Action: "resume"}, 200, false)
	require.Equal(t, 50*time.Second, w.RestUntil.Sub(now))
	for i, a := range []Actual{{Status: "completed", Bodyweight: true, Reps: ptr(8)}, {Status: "completed", DurationSeconds: ptr(30)}, {Status: "skipped"}} {
		first.Version = w.Version
		first.SetID = m.Sets[i+1].ID
		first.Actual = &a
		w = f.call("POST", action, first, 200, false)
	}
	before, err := s.ActualTraining(ctx, f.uid)
	require.NoError(t, err)
	require.False(t, before.Available)
	now = now.Add(time.Minute)
	end := Command{Action: "finish", Version: w.Version, Feedback: "测试反馈"}
	w = f.call("POST", action, end, 200, false)
	w = f.call("POST", action, end, 200, false)
	require.Equal(t, "2026-12-15", w.TrainingDate)
	require.Equal(t, int64(70), w.ElapsedSeconds)
	require.Equal(t, 4, w.PlannedSets)
	require.Equal(t, 3, w.CompletedSets)
	require.Equal(t, 3, w.EffectiveSets)
	require.Equal(t, 1, w.SkippedSets)
	require.Equal(t, 125., *w.VolumeKg)
	require.Positive(t, f.invalidated)
	summary, err = s.plans.TrainingSummary(ctx, f.uid)
	require.NoError(t, err)
	require.Equal(t, 1, *summary.ActualTraining.Sessions)
	require.Equal(t, 3, *summary.ActualTraining.TotalSets)
	require.Equal(t, 4, *summary.ActualTraining.PlannedSets)
	profile, err = f.profile.AIContext(ctx, f.uid)
	require.NoError(t, err)
	require.Equal(t, 3, *profile.TrainingStats.Recent4WSets)
	require.Equal(t, 1, *profile.TrainingStats.Recent4WSessions)
	correction := Command{Version: w.Version, Action: "correct", MoveID: m.ID, SetID: m.Sets[0].ID, Actual: &Actual{Status: "skipped"}}
	w = f.call("POST", action, correction, 200, false)
	require.Equal(t, 2, w.CompletedSets)
	require.Nil(t, w.VolumeKg)
	require.Equal(t, "测试反馈", w.Feedback)
	day, err := s.Overview(ctx, f.uid, "2026-12-15")
	require.NoError(t, err)
	require.Len(t, day.Items, 1)
	require.Equal(t, 2, day.Items[0].CompletedSets)
	overview, err := s.Overview(ctx, f.uid, "")
	require.NoError(t, err)
	require.Equal(t, 2, overview.Weeks[3].EffectiveSets)
	require.Nil(t, overview.Current)
	profile, err = f.profile.AIContext(ctx, f.uid)
	require.NoError(t, err)
	require.Equal(t, 2, *profile.TrainingStats.Recent4WSets)
	var n int
	require.NoError(t, f.db.Raw("SELECT count(*) FROM workout_revisions WHERE workout_id=?", w.ID).Scan(&n).Error)
	require.Equal(t, 2, n)
	require.NoError(t, f.db.Raw("SELECT count(*) FROM journal_pages WHERE user_id=? AND body='保留正文' AND version=3", f.uid).Scan(&n).Error)
	require.Equal(t, 1, n)
	w = f.call("POST", "", Start{Key: uuid.NewString()}, 200, false)
	w = f.call("POST", fmt.Sprintf("/%d/actions", w.ID), Command{Action: "add_move", Name: "旧版动作", Version: 1}, 200, false)
	history, err := s.History(ctx, f.uid, w.Moves[0].ID)
	require.NoError(t, err)
	require.Len(t, history, 1)
	require.Len(t, history[0].Sets, 2)
	now = now.AddDate(0, 0, 28)
	stats, err := s.ActualTraining(ctx, f.uid)
	require.NoError(t, err)
	require.False(t, stats.Available)
}

func TestSwapAndFreeMySQL(t *testing.T) {
	f := sample(t)
	w := f.call("POST", "", Start{uuid.NewString(), &f.pid, ptr(3), ptr(5)}, 200, false)
	path := fmt.Sprintf("/%d/actions", w.ID)
	m := w.Moves[0]
	c := Command{Action: "replace", MoveID: m.ID, Reason: "器械占用", ExerciseID: &f.from, Version: 1}
	f.call("POST", path, c, 400, false)
	c.ExerciseID = &f.to
	w = f.call("POST", path, c, 200, false)
	require.Equal(t, f.from, *w.Moves[0].Target.ExerciseID)
	require.Equal(t, f.to, *w.Moves[0].ExerciseID)
	w = f.call("POST", path, Command{Action: "add_set", MoveID: m.ID, Version: 2}, 200, false)
	require.Len(t, w.Moves[0].Sets, 2)
	w = f.call("POST", path, Command{Action: "remove_set", MoveID: m.ID, Version: 3, SetID: w.Moves[0].Sets[1].ID}, 200, false)
	require.Equal(t, 1, w.PlannedSets)
	f.call("POST", path, Command{Action: "abandon", Version: 4}, 200, false)
	f.call("POST", path, Command{Action: "resume", Version: 5}, 409, false)
	w = f.call("POST", "", Start{Key: uuid.NewString()}, 200, false)
	path = fmt.Sprintf("/%d/actions", w.ID)
	w = f.call("POST", path, Command{Action: "add_move", Version: 1, ExerciseID: &f.from}, 200, false)
	m = w.Moves[0]
	var wg sync.WaitGroup
	outcomes := make(chan error, 2)
	for _, reps := range []int{8, 9} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.svc.Change(context.Background(), f.uid, w.ID, Command{Action: "save", Version: 2, MoveID: m.ID, SetID: m.Sets[0].ID, Actual: &Actual{Status: "completed", Reps: &reps, Warmup: true}})
			outcomes <- err
		}()
	}
	wg.Wait()
	require.ElementsMatch(t, []error{nil, conflict}, []error{<-outcomes, <-outcomes})
	w = f.call("POST", path, Command{Action: "finish", Version: 3}, 200, false)
	require.Equal(t, 0, w.EffectiveSets)
	require.Equal(t, 0, w.PlannedSets)
	require.Nil(t, w.VolumeKg)
	stats, err := f.svc.ActualTraining(context.Background(), f.uid)
	require.NoError(t, err)
	require.Equal(t, 1, *stats.Sessions)
}

func TestFreeSwapAndRollbackMySQL(t *testing.T) {
	f := sample(t)
	w := f.call("POST", "", Start{Key: uuid.NewString()}, 200, false)
	path := fmt.Sprintf("/%d/actions", w.ID)
	w = f.call("POST", path, Command{Action: "add_move", Version: 1, ExerciseID: &f.from}, 200, false)
	m := w.Moves[0]
	w = f.call("POST", path, Command{Action: "replace", Version: 2, MoveID: m.ID, ExerciseID: &f.to, Reason: "临时替换"}, 200, false)
	require.Equal(t, 0, w.PlannedSets)
	require.Equal(t, m.Name, w.Moves[0].Target.Name)
	cmd := Command{Action: "save", Version: 3, MoveID: m.ID, SetID: m.Sets[0].ID, Actual: &Actual{Status: "completed", DurationSeconds: ptr(30)}}
	f.call("POST", path, cmd, 200, false)
	f.call("POST", path, Command{Action: "finish", Version: 4}, 200, false)
	cmd.Action, cmd.Version, cmd.Actual = "correct", 5, &Actual{Status: "skipped"}
	f.call("POST", path, cmd, 400, false)
	w = f.call("GET", fmt.Sprintf("/%d", w.ID), nil, 200, false)
	require.Equal(t, uint64(5), w.Version)
	require.Equal(t, "completed", w.Moves[0].Sets[0].Status)
	require.Equal(t, m.Name, w.Moves[0].Target.Name)
}

func TestValidationAndVolume(t *testing.T) {
	for _, a := range []Actual{{Status: "completed"}, {Status: "completed", Reps: ptr(0)}, {Status: "completed", Reps: ptr(10), WeightKg: ptr(-2.)}, {Status: "skipped", Reps: ptr(5)}, {Status: "completed", DurationSeconds: ptr(5), RPE: ptr(11.)}, {Status: "completed", Reps: ptr(5), Bodyweight: true, WeightKg: ptr(0.)}} {
		require.Error(t, a.validate())
	}
	w := Workout{Moves: []Move{{Sets: []Set{{Actual: Actual{Status: "completed", Reps: ptr(8)}}, {Actual: Actual{Status: "completed", Reps: ptr(8), WeightKg: ptr(5.), Warmup: true}}}}}}
	w.recount()
	require.Nil(t, w.VolumeKg)
	require.Equal(t, 1, w.EffectiveSets)
}
