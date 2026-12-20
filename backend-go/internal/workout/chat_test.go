package workout

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"lefit/backend/internal/privacy"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"lefit/backend/internal/ai"
	"lefit/backend/internal/chat"
	"lefit/backend/internal/chat/handler"
	"lefit/backend/internal/chat/repository"
	"lefit/backend/internal/chat/service"
	"lefit/backend/internal/daily"
	"lefit/backend/internal/middleware"
)

const chatSecret = "local-acceptance-only-internal-key"

func agentFixture(t *testing.T) *fixture {
	return agentFixtureAt(t, time.Time{})
}
func agentFixtureAt(t *testing.T, at time.Time) *fixture {
	f := cycleFixture(t)
	if !at.IsZero() {
		f.svc.now = func() time.Time { return at }
	}
	internal := f.router.Group("", middleware.InternalAuth(chatSecret))
	RegisterChatFacts(internal, f.svc)
	daily.RegisterInternal(internal, daily.New(f.db, nil))
	now := f.svc.clock()
	date := now.Format(time.DateOnly)
	weekday := (int(now.Weekday())+6)%7 + 1
	run := func(sql string, a ...any) { require.NoError(t, f.db.Exec(sql, a...).Error) }
	run("INSERT INTO workouts(user_id,start_key,title,training_date,started_at,status,version,planned_sets,effective_sets,completed_sets) VALUES(?,UUID(),'test',?,?,'finished',2,12,3,4)", f.uid, plus(date, -weekday), plus(date, -weekday))
	run("INSERT INTO food_checkins(user_id,request_id,meal,occurred_at,checkin_date,total_calories_min,total_calories_max) VALUES(?,UUID(),'breakfast',?,?,300,350)", f.uid, now, date)
	run("INSERT INTO food_checkin_items(checkin_id,item_key,item_name,category,calories_min,calories_max,source) SELECT id,'item','private','food',300,350,'manual' FROM food_checkins WHERE user_id=?", f.uid)
	for i, status := range []string{"complete", "degraded"} {
		run("INSERT INTO pose_sessions(user_id,action_type,view_angle,rule_version,started_at,status,data_status,quality_score) VALUES(?,'squat','front','squat-v1',?,'finished',?,80)", f.uid, now.Add(time.Duration(i-2)*time.Minute), status)
	}
	run("INSERT INTO pose_reports(session_id,stats_json,data_status) SELECT id,JSON_OBJECT('action_type',action_type,'view_angle',view_angle,'started_at',DATE_FORMAT(started_at,'%Y-%m-%dT%H:%i:%s+08:00'),'sets',JSON_ARRAY(),'issues',JSON_ARRAY(),'quality_score',quality_score),data_status FROM pose_sessions WHERE user_id=?", f.uid)
	run("INSERT INTO pose_issue_events(session_id,code,severity,started_at_ms,duration_frames,set_index) SELECT id,IF(data_status='complete','knee_valgus','heel_lift'),'high',50,5,0 FROM pose_sessions WHERE user_id=?", f.uid)
	name := uuid.NewString()
	run("INSERT INTO equipment_categories(name) VALUES(?)", name)
	run("INSERT INTO equipment(category_id,name,summary,status) SELECT id,?,'test','published' FROM equipment_categories WHERE name=?", name, name)
	var id uint64
	require.NoError(t, f.db.Raw("SELECT id FROM equipment WHERE name=?", name).Scan(&id).Error)
	run("INSERT INTO equipment_exercises VALUES(?,?)", id, f.from)
	run("UPDATE training_plans SET session_duration_min=60, plan_json=JSON_SET(plan_json,'$.days[0].day_index',6,'$.days[1].exercises[0].equipment_id',?,'$.days[1].exercises[0].sets',4) WHERE id=?", id, f.pid)
	_, err := f.svc.createCycle(context.Background(), f.uid, CreateCycle{f.pid, date, []int{weekday, weekday%7 + 1}})
	require.NoError(t, err)
	f.survey(date, 30, 0, false)
	return f
}
func TestAgentFactsMySQL(t *testing.T) {
	f := agentFixture(t)
	today := f.svc.clock().Format(time.DateOnly)
	before := f.calendar()
	svc := service.New(repository.New(f.db), nil, nil)
	chat.RegisterRoutes(f.router.Group("/api/v1"), handler.New(svc))
	admin := httptest.NewRequest("GET", "/api/v1/chat/sessions", nil)
	admin.Header.Set("Authorization", "Bearer other")
	recorder := httptest.NewRecorder()
	f.router.ServeHTTP(recorder, admin)
	require.Equal(t, 403, recorder.Code)
	// Legacy JSON installed by earlier releases remains readable without any rewrite.
	session, err := svc.CreateSession(context.Background(), f.uid)
	require.NoError(t, err)
	require.NoError(t, f.db.Exec("INSERT INTO chat_messages(message_id,session_id,user_id,role,content,status,intent,structured_result) VALUES(UUID(),?,?,'assistant','旧回答','completed','training_plan',JSON_OBJECT('schema_version','1.0'))", session.ID, f.uid).Error)
	history := httptest.NewRecorder()
	f.router.ServeHTTP(history, httptest.NewRequest("GET", fmt.Sprintf("/api/v1/chat/sessions/%d/messages", session.ID), nil))
	require.Equal(t, 200, history.Code)
	require.Contains(t, history.Body.String(), "schema_version")
	require.NotContains(t, history.Body.String(), "chat.v1")
	ask := func(uid uint64, query, key string, code int) string {
		req := httptest.NewRequest("GET", fmt.Sprintf("/internal/v1/users/%d/chat-facts?from=%s&to=%s&%s", uid, today, today, query), nil)
		req.Header.Set("X-Internal-Key", key)
		w := httptest.NewRecorder()
		f.router.ServeHTTP(w, req)
		require.Equal(t, code, w.Code, w.Body.String())
		return w.Body.String()
	}
	q := "pose=squat&plan=1&training=1&food=1"
	ask(f.uid, q, "", 403)
	ask(f.uid, q+"&user_id=123", chatSecret, 400)
	ask(f.uid, "pose=unknown", chatSecret, 400)
	a := ask(f.uid, q, chatSecret, 200)
	for _, key := range []string{"膝内扣", "测试替代", "kcal_min\":300", "complete_days\":0"} {
		require.Contains(t, a, key)
	}
	for _, key := range []string{"脚跟抬起", "private", "input_version", "sleep_hours", "\"key\":"} {
		require.NotContains(t, a, key)
	}
	require.NotContains(t, ask(f.other, q, chatSecret, 200), "膝内扣")
	require.Contains(t, ask(f.uid, "pose=plank", chatSecret, 200), "\"pose\":null")
	require.Equal(t, before.Slots, f.calendar().Slots)
	require.Equal(t, before.History, f.calendar().History)
}

func TestAgentsDesktop(t *testing.T) {
	python := os.Getenv("LEFIT_AGENTS_PYTHON")
	if python == "" {
		t.Skip("opt in local Chromium + Python")
	}
	f := agentFixture(t)
	before := f.calendar()
	for _, id := range []uint64{f.uid, f.other} {
		for _, purpose := range []string{"health", "ai"} {
			state, err := privacy.Current(f.db, id)
			require.NoError(t, err)
			require.NoError(t, privacy.Change(f.db, id, privacy.Decision{Purpose: purpose, Action: "grant", Version: privacy.Version, Revision: &state.Revision}))
		}
	}
	api := f.router.Group("/api/v1")
	privacy.Register(api, f.db, nil)
	private := gin.New()
	private.Use(middleware.RequestID(), middleware.InternalAuth(chatSecret))
	privacy.Internal(private, f.db)
	RegisterChatFacts(private, f.svc)
	daily.RegisterInternal(private, daily.New(f.db, nil))
	upstream := httptest.NewServer(private)
	defer upstream.Close()
	server := httptest.NewServer(f.router)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	py := exec.CommandContext(ctx, python, "-c", `
import sys,uvicorn,socket
from app.main import create_app
from app.config import Settings
settings=Settings(_env_file=None, internal_secret=sys.argv[2],model_api_key="local",
    model_base_url=sys.argv[1],embedding_api_key="fixture",embedding_base_url=sys.argv[1],
    go_internal_base_url=sys.argv[1],checkpointer_backend="memory",pg_pool_max=1,log_level="warning")
app=create_app(settings,sticker_renderer=object())
sock=socket.socket()
sock.bind(("127.0.0.1",0))
print(sock.getsockname()[1],flush=True)
uvicorn.Server(uvicorn.Config(app,log_level="warning",access_log=False)).run(sockets=[sock])
`, upstream.URL, chatSecret)
	py.Dir = "../../../ai-service"
	py.Stderr = os.Stderr
	out, err := py.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, py.Start())
	defer func() { cancel(); _ = py.Wait() }()
	port, err := bufio.NewReader(out).ReadString('\n')
	require.NoError(t, err)
	addr := "http://127.0.0.1:" + strings.TrimSpace(port)
	require.Eventually(t, func() bool {
		r, err := http.Get(addr + "/healthz")
		if err != nil {
			return false
		}
		defer r.Body.Close()
		return r.StatusCode == 200
	}, 10*time.Second, 100*time.Millisecond)
	client := ai.NewClient(addr, chatSecret, 20*time.Second, nil)
	defer client.CloseIdleConnections()

	svc := service.New(repository.New(f.db), client, nil).WithPlanSaver(f.svc.plans).WithResources(f.svc.ResourceFacts)
	chat.RegisterRoutes(api, handler.New(svc))
	session, err := svc.CreateSession(ctx, f.uid)
	require.NoError(t, err)
	require.NoError(t, f.db.Exec("UPDATE chat_sessions SET title='离线验收' WHERE id=?", session.ID).Error)
	equipmentID := desktopRoutes(t, f)
	cmd := exec.CommandContext(ctx, "node", "scripts/agents-desktop.cjs", server.URL, fmt.Sprint(session.ID), fmt.Sprint(equipmentID))
	cmd.Dir = "../../../frontend"
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	require.NoError(t, cmd.Run())
	after := f.calendar()
	require.Equal(t, before.Slots, after.Slots)
	require.Equal(t, before.History, after.History)
	var count int
	require.NoError(t, f.db.Raw("SELECT COUNT(*) FROM training_plans WHERE user_id=?", f.uid).Scan(&count).Error)
	require.Equal(t, 1, count)
	var raw string
	require.NoError(t, f.db.Raw("SELECT structured_result FROM chat_messages WHERE session_id=? AND intent='training_plan' AND status='completed' AND plan_id IS NULL", session.ID).Scan(&raw).Error)
	require.True(t, json.Valid([]byte(raw)))
}
