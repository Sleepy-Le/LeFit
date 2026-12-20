package workout

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"lefit/backend/internal/daily"
)

func cycleFixture(t *testing.T) *fixture {
	f := sample(t)
	require.NoError(t, f.db.Exec("INSERT INTO user_profiles(user_id,gender,birth_year,height_cm,current_weight_kg,experience_level,goal,weekly_training_days,session_duration_min,available_equipment,injury_status) VALUES(?,'other',2000,170,60,'beginner','maintain',2,30,'[]','none')", f.uid).Error)
	return f
}
func (f *fixture) survey(date string, minutes, fatigue int, discomfort bool) {
	a := daily.Answers{Minutes: &minutes, Fatigue: &fatigue, Discomfort: &discomfort, Equipment: []uint64{}, Soreness: []string{}, SleepHours: ptr(7.0)}
	raw, _ := json.Marshal(a)
	require.NoError(f.t, f.db.Exec("INSERT INTO daily_states(user_id,state_date,answers,version,food_version,updated_at) VALUES(?,?,?,1,'',NOW()) ON DUPLICATE KEY UPDATE answers=VALUES(answers),version=version+1", f.uid, date, string(raw)).Error)
}
func (f *fixture) calendar() Calendar {
	v, err := f.svc.calendar(context.Background(), f.uid)
	require.NoError(f.t, err)
	return v
}
func command(x CycleSlot, action string) CycleCommand {
	return CycleCommand{CycleID: x.CycleID, SlotID: x.ID, Version: x.Version, Action: action}
}
func (f *fixture) act(in CycleCommand) CycleSlot {
	x, err := f.svc.cycleAction(context.Background(), f.uid, in)
	require.NoError(f.t, err)
	return x
}
func (f *fixture) execute(x CycleSlot) Workout {
	t := f.t
	slot := f.act(command(x, "start"))
	w := f.call("GET", fmt.Sprintf("/%d", *slot.WorkoutID), nil, 200, false)
	require.Equal(t, fmt.Sprintf("cycle:%d/slot:%d/v%d", x.CycleID, x.ID, x.Version), *w.PlanVersion)
	for _, m := range w.Moves {
		for _, set := range m.Sets {
			w = f.call("POST", fmt.Sprintf("/%d/actions", w.ID), Command{Version: w.Version, Action: "save", MoveID: m.ID, SetID: set.ID, Actual: &Actual{Status: "completed", Reps: ptr(8), RPE: ptr(7.0)}}, 200, false)
		}
	}
	w = f.call("POST", fmt.Sprintf("/%d/actions", w.ID), Command{Version: w.Version, Action: "finish", Feedback: "合成反馈"}, 200, false)
	require.Equal(t, w.PlannedSets, w.EffectiveSets)
	return w
}
func TestCycleTwoWeeksMySQL(t *testing.T) {
	f := cycleFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, shanghai)
	f.svc.now = func() time.Time { return now }
	day := func() string { return now.Format(time.DateOnly) }
	require.NoError(t, f.db.Exec("UPDATE training_plans SET status='generated',adopted_at=NULL,plan_json=JSON_SET(plan_json,'$.days[1].exercises[0].sets',4) WHERE id=?", f.pid).Error)
	in := CreateCycle{PlanID: f.pid, StartDate: day(), Weekdays: []int{1, 2}}
	_, err := f.svc.createCycle(ctx, f.uid, in)
	require.Error(t, err)
	_, err = f.svc.plans.Adopt(ctx, f.uid, f.pid)
	require.Error(t, err, "unreviewed legacy previews cannot be adopted")
	require.NoError(t, f.db.Exec("INSERT INTO chat_sessions(user_id,thread_id,title) VALUES(?,UUID(),'fixture')", f.uid).Error)
	require.NoError(t, f.db.Exec(`INSERT INTO chat_messages(message_id,session_id,user_id,role,content,status,intent,plan_id,structured_result)
    SELECT p.assistant_message_id,s.id,p.user_id,'assistant','fixture','completed','training_plan',p.id,
    JSON_OBJECT('format','chat.v1','origin','ai_generated','review_version','23.1','structured',p.plan_json)
    FROM training_plans p JOIN chat_sessions s ON p.user_id=s.user_id WHERE p.id=?`, f.pid).Error)
	original, err := f.svc.plans.Adopt(ctx, f.uid, f.pid)
	require.NoError(t, err)
	_, err = f.svc.createCycle(ctx, f.other, in)
	require.Error(t, err)
	_, err = f.svc.createCycle(ctx, f.uid, in)
	require.NoError(t, err)
	_, err = f.svc.createCycle(ctx, f.uid, in)
	require.ErrorIs(t, err, cycleConflict)
	v := f.calendar()
	require.Len(t, v.Slots, 8)
	require.Empty(t, v.Advice)
	f.call("POST", "", Start{uuid.NewString(), &f.pid, ptr(1), ptr(2)}, 409, false)
	first := f.execute(v.Slots[0])
	require.Equal(t, 4, first.PlannedSets)
	f.survey(day(), 30, 2, false)
	now = now.AddDate(0, 0, 1)
	f.survey(day(), 15, 0, false)
	x := v.Slots[1]
	p := f.calendar().Advice[x.ID]
	require.NotEmpty(t, p.Key)
	require.Equal(t, p.Key, f.calendar().Advice[x.ID].Key)
	require.Equal(t, 2, p.After.Targets[0].Sets)
	cmd := command(x, "reject")
	cmd.Key = p.Key
	f.act(cmd)
	require.Empty(t, f.calendar().Advice)
	cmd.Action = "accept"
	_, err = f.svc.cycleAction(ctx, f.uid, cmd)
	require.ErrorIs(t, err, cycleConflict)
	f.survey(day(), 15, 2, false)
	cmd.Key = f.calendar().Advice[x.ID].Key
	f.survey(day(), 15, 2, true)
	require.True(t, f.calendar().Paused)
	_, err = f.svc.cycleAction(ctx, f.uid, cmd)
	require.ErrorIs(t, err, cycleConflict)
	f.survey(day(), 15, 2, false)
	_, err = f.svc.cycleAction(ctx, f.uid, cmd)
	require.ErrorIs(t, err, cycleConflict)
	cmd.Key = f.calendar().Advice[x.ID].Key
	f.raceActions(cmd, cmd)
	x = f.calendar().Slots[1]
	require.Equal(t, 2, x.Version)
	second := f.execute(x)
	require.Equal(t, 2, second.PlannedSets)
	_, err = f.svc.cycleAction(ctx, f.uid, command(x, "undo"))
	require.ErrorIs(t, err, cycleConflict)
	now = now.AddDate(0, 0, 6)
	f.survey(day(), 30, 0, false)
	v = f.calendar()
	require.Equal(t, "reduce", v.Review.Outcome)
	require.Equal(t, 2, v.Review.Finished)
	require.Equal(t, 6, v.Review.Facts.Training.Effective)
	require.Equal(t, 0, v.Review.Facts.Food.CompleteDays)
	x = v.Slots[2]
	cmd = command(x, "accept")
	cmd.Key = v.Advice[x.ID].Key
	third := f.execute(f.act(cmd))
	require.Equal(t, 3, third.EffectiveSets)
	stale := command(v.Slots[3], "accept")
	stale.Key = v.Advice[v.Slots[3].ID].Key
	now = now.AddDate(0, 0, 1)
	f.survey(day(), 30, 0, false)
	_, err = f.svc.cycleAction(ctx, f.uid, stale)
	require.ErrorIs(t, err, cycleConflict)
	now = now.AddDate(0, 0, 6)
	require.Equal(t, "maintain", f.calendar().Review.Outcome)
	unchanged, err := f.svc.plans.Get(ctx, f.uid, f.pid)
	require.NoError(t, err)
	require.JSONEq(t, string(original.PlanJSON), string(unchanged.PlanJSON))
	require.Equal(t, first, f.call("GET", fmt.Sprintf("/%d", first.ID), nil, 200, false))
}
func (f *fixture) raceActions(a, b CycleCommand) {
	results := make(chan error, 2)
	for _, in := range []CycleCommand{a, b} {
		go func() { _, err := f.svc.cycleAction(context.Background(), f.uid, in); results <- err }()
	}
	e1, e2 := <-results, <-results
	if e1 != nil {
		e1, e2 = e2, e1
	}
	require.NoError(f.t, e1)
	require.ErrorIs(f.t, e2, cycleConflict)
}
func TestCycleScheduleMySQL(t *testing.T) {
	f := cycleFixture(t)
	ctx := context.Background()
	f.svc.now = func() time.Time { return time.Date(2026, 12, 7, 11, 0, 0, 0, shanghai) }
	in := CreateCycle{PlanID: f.pid, StartDate: "2026-12-07", Weekdays: []int{1, 2}}
	c, err := f.svc.createCycle(ctx, f.uid, in)
	require.NoError(t, err)
	x := f.calendar().Slots[1]
	a := command(x, "move")
	a.Date = "2026-12-09"
	b := a
	b.Date = "2026-12-10"
	_, err = f.svc.cycleAction(ctx, f.other, a)
	require.Error(t, err)
	f.raceActions(a, b)
	for _, action := range []string{"move", "skip", "rest"} {
		if action != "move" {
			f.act(command(f.calendar().Slots[1], action))
		}
		v := f.calendar()
		cmd := command(v.Slots[1], "undo")
		cmd.EventID = v.History[0].ID
		restored := f.act(cmd)
		require.Equal(t, x.Schedule, restored.Schedule)
		require.Greater(t, restored.Version, x.Version)
	}
	f.act(CycleCommand{CycleID: c.ID, Action: "end"})
	require.Nil(t, f.calendar().Cycle)
	require.NotEmpty(t, f.calendar().History)
	_, err = f.svc.createCycle(ctx, f.uid, in)
	require.NoError(t, err)
	for _, test := range []struct {
		body string
		code int
	}{{`{"action":"skip","user_id":1}`, 400}, {fmt.Sprintf(`{"action":"end","cycle_id":%d}`, c.ID), 404}} {
		req := httptest.NewRequest("POST", "/api/v1/cycles/actions", bytes.NewBufferString(test.body))
		req.Header.Set("Authorization", "Bearer other")
		out := httptest.NewRecorder()
		f.router.ServeHTTP(out, req)
		require.Equal(t, test.code, out.Code)
	}
}
func TestCycleEquipmentMySQL(t *testing.T) {
	f := cycleFixture(t)
	date := "2026-12-07"
	f.svc.now = func() time.Time { return time.Date(2026, 12, 7, 11, 0, 0, 0, shanghai) }
	name := uuid.NewString()
	require.NoError(t, f.db.Exec("INSERT INTO equipment_categories(name) VALUES(?)", name).Error)
	require.NoError(t, f.db.Exec("INSERT INTO equipment(category_id,name,summary,status) SELECT id,?,'test','published' FROM equipment_categories WHERE name=?", name, name).Error)
	var id uint64
	require.NoError(t, f.db.Raw("SELECT id FROM equipment WHERE name=?", name).Scan(&id).Error)
	require.NoError(t, f.db.Exec("INSERT INTO equipment_exercises VALUES(?,?)", id, f.from).Error)
	require.NoError(t, f.db.Exec("UPDATE training_plans SET plan_json=JSON_SET(plan_json,'$.days[0].day_index',6,'$.days[1].exercises[0].equipment_id',?) WHERE id=?", id, f.pid).Error)
	_, err := f.svc.createCycle(context.Background(), f.uid, CreateCycle{f.pid, date, []int{1, 2}})
	require.NoError(t, err)
	f.survey(date, 30, 0, false)
	v := f.calendar()
	x := v.Slots[0]
	cmd := command(x, "accept")
	cmd.Key = v.Advice[x.ID].Key
	require.NotEmpty(t, cmd.Key)
	require.NoError(t, f.db.Exec("INSERT INTO user_conditions(user_id,body_part,description,status) VALUES(?,'肩','限制','active')", f.uid).Error)
	require.Empty(t, f.calendar().Advice)
	_, err = f.svc.cycleAction(context.Background(), f.uid, cmd)
	require.ErrorIs(t, err, cycleConflict)
	require.NoError(t, f.db.Exec("UPDATE user_conditions SET status='resolved' WHERE user_id=?", f.uid).Error)
	cmd.Key = f.calendar().Advice[x.ID].Key
	x = f.act(cmd)
	undo := command(x, "undo")
	undo.EventID = f.calendar().History[0].ID
	x = f.act(undo)
	require.Equal(t, 3, x.Version)
	require.Equal(t, f.from, *x.Targets[0].ExerciseID)
	cmd = command(x, "accept")
	cmd.Key = f.calendar().Advice[x.ID].Key
	w := f.execute(f.act(cmd))
	require.Equal(t, f.to, *w.Moves[0].ExerciseID)
	require.Nil(t, w.Moves[0].EquipmentID)
}
func TestCycleEvidence(t *testing.T) {
	var r constraints
	require.NoError(t, json.Unmarshal(vocabulary, &r))
	require.Equal(t, "shoulder-overhead", r.blocked([]string{"肩"}, "Bench Press"))
	a := observation{Action: "squat", Angle: "front", Rule: "1", Codes: "knee_valgus"}
	b := a
	b.Angle = "side"
	_, issues := compareReports([]observation{a, b, a})
	require.Empty(t, issues)
	pairs, issues := compareReports([]observation{a, a})
	require.Equal(t, 1, pairs)
	require.Len(t, issues, 1)
}
func TestCycleDesktop(t *testing.T) {
	if os.Getenv("LEFIT_CYCLE_DESKTOP") != "1" {
		t.Skip("opt in desktop")
	}
	f := cycleFixture(t)
	now := f.svc.clock()
	f.survey(now.Format(time.DateOnly), 15, 0, false)
	server := httptest.NewServer(f.router)
	defer server.Close()
	cmd := exec.Command("node", "scripts/cycle-desktop.cjs", server.URL, fmt.Sprint((int(now.Weekday())+6)%7+1))
	cmd.Dir = "../../../frontend"
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	require.NoError(t, cmd.Run())
}

func TestCycleIncompleteFoodAndPoseMySQL(t *testing.T) {
	f := cycleFixture(t)
	f.svc.now = func() time.Time { return time.Date(2026, 12, 7, 11, 0, 0, 0, shanghai) }
	date := "2026-12-07"
	_, err := f.svc.createCycle(context.Background(), f.uid, CreateCycle{f.pid, date, []int{1, 2}})
	require.NoError(t, err)
	f.survey(date, 30, 0, false)
	run := func(query string, args ...any) { require.NoError(t, f.db.Exec(query, args...).Error) }
	run("INSERT INTO food_checkins(user_id,request_id,meal,occurred_at,checkin_date,total_calories_min,total_calories_max) VALUES(?,UUID(),'breakfast',?,?,300,350)", f.uid, date, date)
	run("INSERT INTO food_checkin_items(checkin_id,item_key,item_name,category,calories_min,calories_max,source) SELECT id,'item','sample','food',300,350,'manual' FROM food_checkins WHERE user_id=?", f.uid)
	require.Empty(t, f.calendar().Advice)
	for i, state := range []string{"complete", "degraded", "complete"} {
		run("INSERT INTO pose_sessions(user_id,action_type,view_angle,rule_version,started_at,status,data_status,quality_score) VALUES(?,'squat','front','squat-v1',?,'finished',?,20)", f.uid, date, state)
		run("INSERT INTO pose_reports(session_id,stats_json,data_status) SELECT id,'{}',data_status FROM pose_sessions WHERE user_id=? ORDER BY id DESC LIMIT 1", f.uid)
		run("INSERT INTO pose_issue_events(session_id,code,severity,started_at_ms,duration_frames,set_index) SELECT id,'knee_valgus','high',50,5,0 FROM pose_sessions WHERE user_id=? ORDER BY id DESC LIMIT 1", f.uid)
		v := f.calendar()
		require.Empty(t, v.Advice)
		if i == 2 {
			require.Contains(t, v.Notice, "复习")
		} else {
			require.NotContains(t, v.Notice, "复习")
		}
	}
	f.survey(date, 30, 2, false)
	v := f.calendar()
	x := v.Slots[0]
	cmd := command(x, "accept")
	cmd.Key = v.Advice[x.ID].Key
	require.Equal(t, 3, f.execute(f.act(cmd)).EffectiveSets)
}
func TestCycleBounds(t *testing.T) {
	require.True(t, fitsSchedule(14, 7, 2))
	require.False(t, fitsSchedule(14, 6, 2))
	require.False(t, fitsSchedule(3, 2, 4))
	for n := 1; n <= 20; n++ {
		for m := 1; m <= 45; m++ {
			result := adjustment{weekly: true, shorten: true, fatigue: true, minutes: m, budget: 45}.sets(n)
			require.GreaterOrEqual(t, result, 1)
			require.LessOrEqual(t, result, n)
		}
	}
}

func TestCycleRotationMySQL(t *testing.T) {
	f := cycleFixture(t)
	f.svc.now = func() time.Time { return time.Date(2026, 12, 7, 11, 0, 0, 0, shanghai) }
	var days []map[string]any
	for i := 8; i >= 1; i-- {
		days = append(days, map[string]any{"day_index": i, "focus": "轮转", "exercises": []Target{{Name: "目标", Reps: ptr("8"), Sets: 2}}})
	}
	raw, err := json.Marshal(days)
	require.NoError(t, err)
	require.NoError(t, f.db.Exec("UPDATE training_plans SET plan_json=JSON_SET(plan_json,'$.days',CAST(? AS JSON)), planned_sessions=8 WHERE id=?", string(raw), f.pid).Error)
	require.NoError(t, f.db.Exec("INSERT INTO training_plans(user_id,assistant_message_id,goal,experience_level,weekly_training_days,session_duration_min,cycle_weeks,split_type,plan_json,status,adopted_at) SELECT user_id,UUID(),goal,experience_level,weekly_training_days,session_duration_min,cycle_weeks,split_type,plan_json,status,NOW() FROM training_plans WHERE id=?", f.pid).Error)
	require.Nil(t, f.calendar().Cycle)
	_, err = f.svc.createCycle(context.Background(), f.uid, CreateCycle{f.pid, "2026-12-07", []int{1, 3, 5}})
	require.NoError(t, err)
	v := f.calendar()
	require.Equal(t, f.pid, v.Cycle.PlanID)
	require.Len(t, v.Slots, 12)
	for i, x := range v.Slots {
		require.Equal(t, 1+i%8, x.DayIndex)
		require.Equal(t, 1+i/3, x.WeekNo)
	}
}
