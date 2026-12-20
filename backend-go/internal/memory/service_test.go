package memory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

	"lefit/backend/internal/ai"
	chat "lefit/backend/internal/chat/repository"
	cr "lefit/backend/internal/checkin/repository"
	"lefit/backend/internal/daily"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/platform/database"
	"lefit/backend/internal/platform/ratelimit"
	redisclient "lefit/backend/internal/platform/redis"
)

type fixture struct {
	t     *testing.T
	db    *gorm.DB
	s     *Service
	a, b  uint64
	r     *gin.Engine
	fails bool
	jobs  []ai.MemoryJob
}

const secret = "fixture-only-internal-secret-12345678"

func setup(t *testing.T) *fixture {
	dsn := os.Getenv("LEFIT_PHASE17_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated lefit_phase17_test")
	}
	cfg, err := mysql.ParseDSN(dsn)
	require.NoError(t, err)
	require.Equal(t, "lefit_phase17_test", cfg.DBName)
	db, err := database.Open(context.Background(), database.Options{DSN: dsn, MaxOpenConns: 4, MaxIdleConns: 2})
	require.NoError(t, err)
	pool, _ := db.DB()
	t.Cleanup(func() { pool.Close() })
	f := &fixture{t: t, db: db, r: gin.New()}
	for _, u := range []*uint64{&f.a, &f.b} {
		name := uuid.NewString()
		f.exec("INSERT INTO users(username,email,password_hash) VALUES(?,?,?)", name, name+"@example.invalid", "!")
		require.NoError(t, db.Raw("SELECT id FROM users WHERE username=?", name).Scan(u).Error)
	}
	f.s = New(db, f)
	f.r.Use(middleware.RequestID(), middleware.ErrorHandler(slog.Default()))
	group := f.r.Group("/api/v1", func(c *gin.Context) {
		c.Set(middleware.ContextUserRoleKey, "USER")
		switch c.GetHeader("Authorization") {
		case "Bearer b":
			c.Set(middleware.ContextUserIDKey, f.b)
		case "ADMIN":
			c.Set(middleware.ContextUserIDKey, f.b)
			c.Set(middleware.ContextUserRoleKey, "ADMIN")
		case "Bearer a":
			c.Set(middleware.ContextUserIDKey, f.a)
		}
	})
	if t.Name() == "TestMemoryDesktop" || t.Name() == "TestMemoryBridge" {
		privacy.Register(group, db, nil)
		f.s.WithPrivacy()
	}
	f.s.Register(group)
	internal := f.r.Group("", middleware.InternalAuth(secret))
	f.s.RegisterInternal(internal)
	daily.RegisterInternal(internal, daily.New(db, nil))
	f.drain()
	return f
}
func (f *fixture) exec(q string, args ...any) {
	f.t.Helper()
	require.NoError(f.t, f.db.Exec(q, args...).Error)
}
func (f *fixture) drain() {
	f.t.Helper()
	for range 500 {
		busy, err := f.s.process(context.Background())
		require.NoError(f.t, err)
		if !busy {
			return
		}
	}
	f.t.Fatal("did not drain")
}
func (f *fixture) call(who, path string, data any, status int) Page {
	f.t.Helper()
	body, err := json.Marshal(data)
	require.NoError(f.t, err)
	method := "POST"
	if data == nil {
		method = "GET"
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Authorization", who)
	if who == "internal" {
		req.Header.Set("X-Internal-Key", secret)
	}
	res := httptest.NewRecorder()
	f.r.ServeHTTP(res, req)
	require.Equal(f.t, status, res.Code, res.Body.String())
	var env struct {
		Data      Page
		RequestID string `json:"request_id"`
	}
	require.NoError(f.t, json.Unmarshal(res.Body.Bytes(), &env))
	require.NotEmpty(f.t, env.RequestID)
	if status == 200 {
		require.Equal(f.t, "private, no-store", res.Header().Get("Cache-Control"))
	}
	return env.Data
}
func (f *fixture) read(uid uint64, mode string, refs ...ref) []Item {
	return f.call("internal", fmt.Sprintf("/internal/v1/users/%d/memories", uid), lookup{mode, refs}, 200).Items
}
func (f *fixture) SyncMemory(_ context.Context, j ai.MemoryJob) error {
	f.jobs = append(f.jobs, j)
	if !j.Remove {
		rows := f.read(j.UserID, "index", ref{j.ID, j.Consent, j.Version})
		require.Len(f.t, rows, 1)
		require.NotEmpty(f.t, rows[0].Content)
	}
	if f.fails {
		return errors.New("offline")
	}
	return nil
}

const path = "/api/v1/memories"

func cmd(action string, consent uint64) Command { return Command{Action: action, Consent: &consent} }
func (f *fixture) send(c Command) Page          { f.t.Helper(); return f.call("Bearer a", path, c, 200) }

func TestMemoryIsolationMySQL(t *testing.T) {
	f := setup(t)
	require.False(t, f.call("Bearer a", path, nil, 200).Enabled)
	f.call("ADMIN", path, nil, 403)
	f.call("", path, nil, 403)
	f.call("", fmt.Sprintf("/internal/v1/users/%d/memories", f.a), lookup{Mode: "manifest"}, 403)
	f.call("Bearer a", path, gin.H{"action": "save", "source_id": f.b}, 400)
	c := cmd("save", 0)
	c.Source = "feedback"
	c.Date = "2026-12-02"
	c.Token = uuid.NewString()
	c.Text = "没空，加班"
	f.call("Bearer a", path, c, 409)
	f.send(cmd("enable", 0))
	f.call("Bearer b", path, cmd("enable", 0), 200)
	c.Consent = cmd("save", 1).Consent
	a := f.send(c).Items[0]
	require.Len(t, f.send(c).Items, 1)
	c.Text = "没空，出差"
	b := f.call("Bearer b", path, c, 200).Items[0]
	f.drain()
	k := ref{a.ID, 1, 1}
	for _, u := range []uint64{f.a, f.b, f.a} {
		r := f.read(u, "manifest")
		require.Len(t, r, 1)
		require.Empty(t, r[0].Content)
		hits := f.read(u, "verify", k, ref{b.ID, 1, 1})
		require.Len(t, hits, 1)
		if u == f.a {
			require.Contains(t, hits[0].Content, "加班")
		} else {
			require.Contains(t, hits[0].Content, "出差")
		}
	}
	d := cmd("edit", 1)
	d.ID = a.ID
	d.Version = 1
	d.Text = "没空，上课"
	f.call("Bearer b", path, d, 404)
	require.Equal(t, uint64(2), f.send(d).Items[0].Version)
	require.Empty(t, f.read(f.a, "verify", k))
	f.call("Bearer a", path, d, 409)
	f.fails = true
	for n := 1; n <= 5; n++ {
		f.exec("UPDATE memories SET due=NOW(3) WHERE id=?", a.ID)
		f.drain()
	}
	require.Equal(t, "failed", f.call("Bearer a", path, nil, 200).Items[0].State)
	f.fails = false
	d.Action = "rebuild"
	d.Text = ""
	d.Version = 2
	f.send(d)
	f.drain()
	require.Equal(t, "没空，上课", f.read(f.a, "verify", ref{a.ID, 1, 3})[0].Content)
	f.send(cmd("disable", 1))
	require.Empty(t, f.read(f.a, "manifest"))
	f.drain()
	require.True(t, f.jobs[len(f.jobs)-1].Remove)
	require.Empty(t, f.send(cmd("clear", 2)).Items)
	f.drain()
	require.Zero(t, f.call("Bearer a", path, nil, 200).Cleaning)
	f.call("Bearer a", path, cmd("enable", 1), 409)
	d.Action = "delete"
	d.ID = b.ID
	d.Version = 1
	f.call("Bearer b", path, d, 200)
	require.Empty(t, f.read(f.b, "verify", ref{b.ID, 1, 1}))
	f.drain()
}

func TestSourceCorrectionMySQL(t *testing.T) {
	f := setup(t)
	f.send(cmd("enable", 0))
	c := cmd("save", 1)
	c.Source = "week"
	c.Date = "2026-12-02"
	f.call("Bearer a", path, c, 400)
	date := c.Date
	f.exec("INSERT INTO workouts(user_id,start_key,title,training_date,started_at,status,version,effective_sets,plan_version,feedback) VALUES(?,UUID(),'private',?,?,'finished',2,3,'cycle:3/slot:4/v2','private')", f.a, date, date)
	f.exec("INSERT INTO food_checkins(user_id,request_id,meal,occurred_at,checkin_date,total_calories_min,total_calories_max) VALUES(?,UUID(),'breakfast',?,?,300,350)", f.a, date, date)
	f.exec("INSERT INTO food_checkin_items(checkin_id,item_key,item_name,category,calories_min,calories_max,source) SELECT id,'item','private','food',300,350,'manual' FROM food_checkins WHERE user_id=?", f.a)
	f.exec("INSERT INTO pose_sessions(user_id,action_type,view_angle,rule_version,started_at,status,data_status,quality_score) VALUES(?,'squat','front','squat-v1',?,'finished','complete',20)", f.a, date)
	f.exec("INSERT INTO pose_reports(session_id,stats_json,data_status) SELECT id,'{}',data_status FROM pose_sessions WHERE user_id=?", f.a)
	f.exec("INSERT INTO pose_issue_events(session_id,code,severity,started_at_ms,duration_frames,set_index) SELECT id,'knee_valgus','high',50,5,0 FROM pose_sessions WHERE user_id=?", f.a)
	save := func(v uint64, minutes int) {
		require.NoError(t, daily.New(f.db, nil).Save(context.Background(), f.a, date, daily.Input{Version: v, Answers: daily.Answers{Minutes: &minutes}}))
	}
	save(0, 0)
	a := f.send(c).Items[0]
	for _, key := range []string{"没空", "饮食", "有效3组", "膝内扣"} {
		require.Contains(t, a.Content, key)
	}
	require.NotContains(t, a.Content, "private")
	require.Equal(t, "cycle:3/slot:4/v2", a.CycleVersions)
	c.Source = "day"
	require.Len(t, f.send(c).Items, 2)
	f.drain()
	save(1, 30)
	require.Empty(t, f.read(f.a, "verify", ref{a.ID, 1, 1}))
	require.Empty(t, f.read(f.a, "manifest"))
	f.drain()
	require.NotContains(t, f.read(f.a, "verify", ref{a.ID, 1, 2})[0].Content, "没空")
	var meal uint64
	require.NoError(t, f.db.Raw("SELECT id FROM food_checkins WHERE user_id=?", f.a).Scan(&meal).Error)
	require.NoError(t, cr.New(f.db).Delete(context.Background(), f.a, meal))
	require.Empty(t, f.read(f.a, "manifest"))
	f.drain()
	require.NotContains(t, f.read(f.a, "verify", ref{a.ID, 1, 3})[0].Content, "饮食")
	f.send(cmd("disable", 1))
	f.drain()
	save(2, 0)
	require.Empty(t, f.read(f.a, "manifest"))
	f.send(cmd("enable", 2))
	f.drain()
	require.Len(t, f.read(f.a, "manifest"), 2)
}

func TestMemoryHistoryAndLeaseMySQL(t *testing.T) {
	f := setup(t)
	f.exec("INSERT INTO chat_sessions(user_id,thread_id) VALUES(?,UUID())", f.a)
	var sid uint64
	require.NoError(t, f.db.Raw("SELECT id FROM chat_sessions WHERE user_id=?", f.a).Scan(&sid).Error)
	for _, content := range []string{"普通回答", "【个人记忆】已删除的旧值"} {
		f.exec("INSERT INTO chat_messages(message_id,session_id,user_id,role,content,status) VALUES(UUID(),?,?,'assistant',?,'completed')", sid, f.a, content)
	}
	rows, err := chat.New(f.db).ListContextMessages(context.Background(), f.a, sid, 10)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "普通回答", rows[0].Content)
	var n int64
	require.NoError(t, f.db.Table("chat_messages").Where("session_id=?", sid).Count(&n).Error)
	require.Equal(t, int64(2), n)
	f.send(cmd("enable", 0))
	c := cmd("save", 1)
	c.Source = "preference"
	c.Date = "2026-12-02"
	c.Text = "偏好早晨训练"
	c.Token = uuid.NewString()
	m := f.send(c).Items[0]
	f.exec("UPDATE memories SET state='running',attempts=1,due=NOW(3) WHERE id=?", m.ID)
	f.drain()
	require.Equal(t, 2, f.call("Bearer a", path, nil, 200).Items[0].Attempts)
	d := cmd("delete", 1)
	d.ID = m.ID
	d.Version = 1
	f.send(d)
	require.Empty(t, f.read(f.a, "index", ref{m.ID, 1, 1}))
	f.drain()
	f.call("Bearer a", path, c, 409)
}

func TestMemoryDesktop(t *testing.T) {
	if os.Getenv("LEFIT_MEMORY_DESKTOP") != "1" {
		t.Skip("opt in desktop")
	}
	f := setup(t)
	day := time.Now().In(zone).Format(time.DateOnly)
	f.exec("INSERT INTO workouts(user_id,start_key,title,training_date,started_at,status,version,effective_sets) VALUES(?,UUID(),'fixture',?,?,'finished',2,3)", f.a, day, day)
	server := httptest.NewServer(f.r)
	defer server.Close()
	command := exec.Command("node", "scripts/memory-desktop.cjs", server.URL)
	command.Dir = "../../../frontend"
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	require.NoError(t, command.Run())
	f.drain()
}

func TestIndexBudgetMySQL(t *testing.T) {
	url := os.Getenv("LEFIT_REDIS_URL")
	if url == "" {
		t.Skip("isolated Redis required")
	}
	f := setup(t)
	f.send(cmd("enable", 0))
	client, err := redisclient.New(context.Background(), redisclient.Options{URL: url})
	require.NoError(t, err)
	defer client.Close()
	f.s.WithLimits(ratelimit.New(client), 1, 2)
	f.s.writes.Scope = uuid.NewString()
	f.s.index.Scope = uuid.NewString()
	c := cmd("save", 1)
	c.Source = "feedback"
	c.Date = "2026-01-01"
	c.Token = uuid.NewString()
	c.Text = "测试"
	id := f.send(c).Items[0].ID
	c.Token = uuid.NewString()
	f.call("Bearer a", path, c, 429)
	require.Len(t, f.call("Bearer a", path, nil, 200).Items, 1)
	f.jobs = nil
	f.drain()
	require.Len(t, f.jobs, 1)
	f.exec("UPDATE memories SET state='pending',due=NOW(3),attempts=0 WHERE id=?", id)
	f.drain()
	require.Len(t, f.jobs, 1)
	m := f.call("Bearer a", path, nil, 200).Items[0]
	require.Equal(t, "retry", m.State)
	require.Zero(t, m.Attempts)
	f.exec("UPDATE memories SET state='failed',attempts=5,due=NOW(3) WHERE id=?", id)
	f.s.index.Scope = uuid.NewString()
	f.drain()
	require.Len(t, f.jobs, 1)
	f.send(cmd("disable", 1))
	f.drain()
	require.Len(t, f.jobs, 2)
	require.True(t, f.jobs[1].Remove)
}
