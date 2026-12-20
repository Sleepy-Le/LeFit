package daily_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"lefit/backend/internal/privacy"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	cd "lefit/backend/internal/checkin/dto"
	cm "lefit/backend/internal/checkin/model"
	cr "lefit/backend/internal/checkin/repository"
	cs "lefit/backend/internal/checkin/service"
	"lefit/backend/internal/daily"
	"lefit/backend/internal/equipment"
	eh "lefit/backend/internal/equipment/handler"
	er "lefit/backend/internal/equipment/repository"
	es "lefit/backend/internal/equipment/service"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/platform/database"
	"lefit/backend/internal/workout"
)

func ptr[T any](v T) *T     { return &v }
func fixedClock() time.Time { return time.Date(2026, 11, 30, 16, 1, 0, 0, time.UTC) }

type fixture struct {
	t           *testing.T
	db          *gorm.DB
	service     *daily.Service
	router      *gin.Engine
	uid, other  uint64
	invalidated []uint64
}

func setup(t *testing.T) *fixture {
	dsn := os.Getenv("LEFIT_PHASE15_TEST_DSN")
	if dsn == "" {
		t.Skip("requires migrated lefit_phase15_test")
	}
	cfg, err := mysql.ParseDSN(dsn)
	require.NoError(t, err)
	require.Equal(t, "lefit_phase15_test", cfg.DBName)
	db, err := database.Open(context.Background(), database.Options{DSN: dsn, MaxOpenConns: 4, MaxIdleConns: 2})
	require.NoError(t, err)
	pool, _ := db.DB()
	t.Cleanup(func() { pool.Close() })
	f := &fixture{t: t, db: db, router: gin.New()}
	for _, id := range []*uint64{&f.uid, &f.other} {
		n := uuid.NewString()
		f.exec("INSERT INTO users(username,email,password_hash) VALUES(?,?,?)", n, n+"@example.invalid", "!")
		require.NoError(t, db.Raw("SELECT id FROM users WHERE username=?", n).Scan(id).Error)
	}
	f.service = daily.New(db, func(_ context.Context, id uint64) { f.invalidated = append(f.invalidated, id) })
	f.service.SetTestClock(fixedClock)
	f.router.Use(middleware.RequestID(), middleware.ErrorHandler(slog.Default()))
	group := f.router.Group("/api/v1", func(c *gin.Context) {
		switch c.GetHeader("Authorization") {
		case "ADMIN":
			c.Set(middleware.ContextUserIDKey, f.other)
			c.Set(middleware.ContextUserRoleKey, "ADMIN")
		case "anonymous":
		default:
			c.Set(middleware.ContextUserIDKey, f.uid)
			c.Set(middleware.ContextUserRoleKey, "USER")
		}
	})
	if t.Name() == "TestDailyDesktop" {
		privacy.Register(group, db, nil)
	}
	daily.Register(group, f.service)
	equipment.RegisterUserRoutes(group, eh.New(es.New(er.New(db), nil, nil, nil)))
	workout.Register(group, workout.New(db, nil, nil))
	daily.RegisterInternal(f.router.Group("", middleware.InternalAuth("test-only")), f.service)
	return f
}
func (f *fixture) exec(q string, args ...any) {
	f.t.Helper()
	require.NoError(f.t, f.db.Exec(q, args...).Error)
}
func (f *fixture) read(date string, uid uint64) daily.View {
	f.t.Helper()
	v, err := f.service.Read(context.Background(), uid, date)
	require.NoError(f.t, err)
	return v
}
func (f *fixture) request(path, who string, body any, status int) []byte {
	f.t.Helper()
	method := "GET"
	if body != nil {
		method = "PUT"
	}
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	req.Header.Set("Authorization", who)
	if who == "internal" {
		req.Header.Set("X-Internal-Key", "test-only")
	}
	res := httptest.NewRecorder()
	f.router.ServeHTTP(res, req)
	require.Equal(f.t, status, res.Code, res.Body.String())
	require.Contains(f.t, res.Body.String(), "request_id")
	return res.Body.Bytes()
}
func (f *fixture) addMeal(date, category string) uint64 {
	key := uuid.NewString()
	f.exec("INSERT INTO food_checkins(user_id,request_id,meal,occurred_at,checkin_date,total_calories_min,total_calories_max) VALUES(?,?,'breakfast',?,?,300,350)", f.uid, key, date, date)
	var id uint64
	require.NoError(f.t, f.db.Raw("SELECT id FROM food_checkins WHERE request_id=?", key).Scan(&id).Error)
	f.exec("INSERT INTO food_checkin_items(checkin_id,item_key,item_name,category,calories_min,calories_max,source) VALUES(?,'item','private',?,IF(?='food',300,NULL),IF(?='food',350,NULL),'manual')", id, category, category, category)
	return id
}
func TestDailyMySQL(t *testing.T) {
	f := setup(t)
	const date = "2026-12-01"
	const path = "/api/v1/daily-state/" + date
	blank := f.read("", f.uid)
	require.Equal(t, date, blank.Date)
	require.Nil(t, blank.Day.Training.Completion)
	require.Nil(t, blank.Day.Food.KcalMin)
	require.Equal(t, "insufficient", blank.Decision.State)
	f.request(path, "anonymous", nil, 403)
	f.request("/api/v1/daily-state/2026-12-02", "", nil, 400)
	f.request(path, "", gin.H{"user_id": f.other}, 400)
	f.request(path, "", gin.H{"equipment_category_ids": []int{99999999}}, 400)
	f.request(path, "", gin.H{"sleep_hours": 7.1}, 400)
	f.addMeal(date, "non_food")
	require.False(t, f.read(date, f.uid).Day.Food.Available)
	f.addMeal(date, "food")
	meal := f.read(date, f.uid)
	require.Equal(t, 1, meal.Day.Food.Entries)
	require.Equal(t, 300, *meal.Day.Food.KcalMin)
	require.Nil(t, meal.Survey.DietComplete)
	f.request(path, "", daily.Input{DietComplete: ptr(true), FoodVersion: blank.Survey.FoodVersion}, 409)
	a := daily.RegularAnswers()
	a.Equipment = []uint64{}
	input := daily.Input{Answers: a, DietComplete: ptr(true), FoodVersion: meal.Survey.FoodVersion}
	f.request(path, "", input, 200)
	f.request(path, "", input, 409)
	require.Equal(t, []uint64{f.uid}, f.invalidated)
	v := f.read(date, f.uid)
	require.Equal(t, 1, v.Day.Food.CompleteDays)
	require.Equal(t, a, v.Survey.Answers)
	require.Equal(t, 1, v.Day.Survey.Days)
	require.Contains(t, string(f.request(path+"?user_id=1", "ADMIN", nil, 200)), `"sleep_hours":null`)
	ip := fmt.Sprintf("/internal/v1/users/%d/daily-state", f.uid)
	f.request(ip, "ADMIN", nil, 403)
	b := string(f.request(ip, "internal", nil, 200))
	for _, field := range []string{`"equipment_category_ids"`, `"soreness"`, `"sleep_hours"`, "private"} {
		require.NotContains(t, b, field)
	}
	require.Contains(t, b, `"complete_days":1`)
	f.exec("INSERT INTO user_profiles(user_id,gender,birth_year,height_cm,current_weight_kg,experience_level,goal,weekly_training_days,session_duration_min,available_equipment,injury_status) VALUES(?,'other',2000,170,60,'beginner','maintain',3,45,'[]','none')", f.uid)
	f.exec("INSERT INTO training_plans(user_id,assistant_message_id,goal,experience_level,weekly_training_days,session_duration_min,cycle_weeks,split_type,plan_json,status,adopted_at) VALUES(?,UUID(),'maintain','beginner',3,45,4,'full','{}','adopted','2026-11-15')", f.uid)
	f.exec("INSERT INTO workouts(user_id,start_key,title,training_date,started_at,status,version,planned_sets,effective_sets,completed_sets,plan_id) SELECT ?,UUID(),'test',?,?,'finished',2,2,3,4,id FROM training_plans WHERE user_id=?", f.uid, date, date, f.uid)
	f.exec("INSERT INTO workout_moves(workout_id,target,name,rest_seconds) SELECT id,JSON_OBJECT('sets',2),'test',60 FROM workouts WHERE user_id=?", f.uid)
	for _, r := range []int{6, 8, 7, 10} {
		f.exec("INSERT INTO workout_sets(move_id,status,reps,rpe,warmup) SELECT m.id,'completed',10,?,? FROM workout_moves m JOIN workouts w ON m.workout_id=w.id WHERE w.user_id=?", r, r == 10, f.uid)
	}
	f.exec("INSERT INTO pose_sessions(user_id,action_type,view_angle,rule_version,started_at,status,data_status) VALUES(?,'squat','front','squat-v1',?,'finished','degraded')", f.uid, date)
	f.exec("INSERT INTO pose_reports(session_id,stats_json,data_status) SELECT id,'{}',data_status FROM pose_sessions WHERE user_id=?", f.uid)
	f.exec("INSERT INTO pose_issue_events(session_id,code,severity,started_at_ms,duration_frames,set_index) SELECT id,'knee_valgus','high',50,5,0 FROM pose_sessions WHERE user_id=?", f.uid)
	v = f.read(date, f.uid)
	require.Equal(t, "as_planned", v.Decision.State)
	require.Equal(t, 100.0, *v.Day.Training.Completion)
	require.Equal(t, 7.0, *v.Day.Training.AvgRPE)
	require.Equal(t, 1, v.Day.Pose.Degraded)
	require.Empty(t, v.Day.Pose.Issues)
	require.False(t, v.Day.Pose.Available)
	f.exec("UPDATE pose_sessions SET data_status='complete',quality_score=85 WHERE user_id=?", f.uid)
	f.exec("UPDATE pose_reports p JOIN pose_sessions s ON p.session_id=s.id SET p.data_status='complete' WHERE s.user_id=?", f.uid)
	require.Equal(t, 1, f.read(date, f.uid).Day.Pose.Issues["knee_valgus"])
	input.Version = 1
	input.Fatigue = ptr(3)
	f.request(path, "", input, 200)
	require.Equal(t, "adjust", f.read(date, f.uid).Decision.State)
	input.Version++
	input.Discomfort = ptr(true)
	f.request(path, "", input, 200)
	v = f.read(date, f.uid)
	require.Equal(t, "pause", v.Decision.State)
	require.Equal(t, "none", v.Profile.InjuryStatus)
	input.Version++
	input.Discomfort = ptr(false)
	input.Fatigue = ptr(0)
	input.Minutes = ptr(15)
	f.request(path, "", input, 200)
	require.Equal(t, "adjust", f.read(date, f.uid).Decision.State)
	f.exec("UPDATE user_profiles SET available_equipment=JSON_ARRAY(9) WHERE user_id=?", f.uid)
	input.Version++
	input.Minutes = ptr(60)
	f.request(path, "", input, 200)
	require.Equal(t, "adjust", f.read(date, f.uid).Decision.State)
	f.exec("INSERT INTO user_conditions(user_id,body_part,description,status) VALUES(?,'test','private','active')", f.uid)
	require.Equal(t, "pause", f.read(date, f.uid).Decision.State)

	var ids struct{ Workout, Move, SetID uint64 }
	require.NoError(t, f.db.Raw("SELECT w.id workout,m.id move,s.id set_id FROM workouts w JOIN workout_moves m ON w.id=m.workout_id JOIN workout_sets s ON s.move_id=m.id WHERE w.user_id=? AND s.rpe=6", f.uid).Scan(&ids).Error)
	changes := workout.New(f.db, nil, nil)
	_, err := changes.Change(context.Background(), f.uid, ids.Workout, workout.Command{Action: "correct", Version: 2, MoveID: ids.Move, SetID: ids.SetID, Actual: &workout.Actual{Status: "skipped"}})
	require.NoError(t, err)
	corrected := f.read("", f.uid)
	require.Equal(t, 2, corrected.Day.Training.Effective)
	require.Equal(t, 7.5, *corrected.Recent.Training.AvgRPE)
}

func TestSlidingMySQL(t *testing.T) {
	f := setup(t)
	const history = "2026-11-25"
	id := f.addMeal(history, "food")
	v := f.read(history, f.uid)
	require.NoError(t, f.service.Save(context.Background(), f.uid, history, daily.Input{DietComplete: ptr(true), FoodVersion: v.Survey.FoodVersion}))
	before := f.read("", f.uid)
	other := f.read("", f.other)
	require.Equal(t, 1, before.Recent.Food.CompleteDays)
	require.Equal(t, 350, *before.Recent.Food.KcalMax)
	ctx := context.Background()
	entries := cs.New(cr.New(f.db), nil, nil, nil, cs.Options{}, nil)
	old, err := entries.Get(ctx, f.uid, id)
	require.NoError(t, err)
	_, err = entries.SaveEntry(ctx, f.uid, id, cd.EntryRequest{RequestID: uuid.NewString(), Meal: "breakfast", OccurredAt: old.OccurredAt,
		Items: []cd.EntryItem{{ID: old.Items[0].ID, Name: "test", Category: "food", PortionValue: ptr(1.0), PortionUnit: ptr("份"), CaloriesMin: ptr(300), CaloriesMax: ptr(420), ProteinGMin: ptr(0.0), ProteinGMax: ptr(4.5)}}})
	require.NoError(t, err)
	after := f.read("", f.uid)
	require.Equal(t, 420, *f.read(history, f.uid).Day.Food.KcalMax)
	require.Equal(t, 420, *after.Recent.Food.KcalMax)
	require.Equal(t, &daily.Grams{0, 4.5}, after.Recent.Food.Protein)
	require.Nil(t, after.Recent.Food.Fat)
	require.NotEqual(t, before.Version, after.Version)
	require.Equal(t, other.Version, f.read("", f.other).Version)
	require.Equal(t, 0, after.Recent.Food.CompleteDays)
	// Exercise the original repository transaction with a fixed historical
	// date, independent of the public 30-day backdating limit.
	require.NoError(t, cr.New(f.db).Edit(ctx, f.uid, id, func(c *cm.FoodCheckin) error {
		c.CheckinDate = "2026-11-24"
		c.OccurredAt = c.OccurredAt.AddDate(0, 0, -1)
		return nil
	}))
	moved := f.read("", f.uid)
	require.Nil(t, moved.Recent.Food.KcalMax)
	require.Equal(t, 420, *moved.Previous.Food.KcalMax)
	require.NoError(t, entries.Delete(ctx, f.uid, id))
	require.Nil(t, f.read("", f.uid).Previous.Food.KcalMax)
}

func TestComparableWeeksMySQL(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	end := fixedClock().In(daily.TestZone)
	for offset := -13; offset <= 0; offset++ {
		date := end.AddDate(0, 0, offset).Format(time.DateOnly)
		f.addMeal(date, "food")
		if offset >= -6 {
			f.addMeal(date, "food")
		}
		view := f.read(date, f.uid)
		require.NoError(t, f.service.Save(ctx, f.uid, date, daily.Input{
			DietComplete: ptr(true), FoodVersion: view.Survey.FoodVersion,
		}))
	}
	full := f.read("", f.uid)
	require.Equal(t, "higher", full.Trend)
	require.Equal(t, 4200, *full.Recent.Food.KcalMin)
	require.Equal(t, 2450, *full.Previous.Food.KcalMax)
	require.Equal(t, 0, full.Recent.Survey.Days)
	f.addMeal(full.Previous.From, "food")
	changed := f.read("", f.uid)
	require.Equal(t, "insufficient", changed.Trend)
	require.Equal(t, 6, changed.Previous.Food.CompleteDays)
	require.Equal(t, full.Recent, changed.Recent)
	require.NoError(t, f.service.Save(ctx, f.uid, full.Date, daily.Input{
		Version: 1, DietComplete: ptr(false), FoodVersion: full.Survey.FoodVersion,
	}))
	require.Equal(t, 1, f.read("", f.uid).Recent.Food.PartialDays)
}

func TestConcurrentDailyMySQL(t *testing.T) {
	f := setup(t)
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, n := range []int{0, 2} {
		go func(fatigue int) {
			<-start
			results <- f.service.Save(context.Background(), f.uid, "2026-12-01", daily.Input{Answers: daily.Answers{Fatigue: &fatigue}})
		}(n)
	}
	close(start)
	first, second := <-results, <-results
	require.ElementsMatch(t, []error{nil, daily.TestConflictError}, []error{first, second})
	require.Equal(t, uint64(1), f.read("", f.uid).Survey.Version)
	require.Equal(t, []uint64{f.uid}, f.invalidated)
}

func TestDailyDesktop(t *testing.T) {
	if os.Getenv("LEFIT_DAILY_DESKTOP") != "1" {
		t.Skip("opt in desktop")
	}
	f := setup(t)
	f.service.SetTestClock(time.Now)
	name := "器械分类" + uuid.NewString()[:8]
	f.exec("INSERT INTO equipment_categories(name) VALUES(?)", name)
	f.exec("INSERT INTO equipment(category_id,name,summary,status) SELECT id,?,'test','published' FROM equipment_categories WHERE name=?", name, name)
	f.addMeal(time.Now().In(daily.TestZone).Format(time.DateOnly), "food")
	server := httptest.NewServer(f.router)
	defer server.Close()
	cmd := exec.Command("node", "scripts/daily-desktop.cjs", server.URL)
	cmd.Dir = "../../../frontend"
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	require.NoError(t, cmd.Run())
}
