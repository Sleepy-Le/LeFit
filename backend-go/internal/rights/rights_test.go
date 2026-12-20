package rights

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"lefit/backend/internal/auth"
	"lefit/backend/internal/auth/dto"
	"lefit/backend/internal/auth/handler"
	"lefit/backend/internal/auth/password"
	refresh "lefit/backend/internal/auth/repository"
	"lefit/backend/internal/auth/service"
	"lefit/backend/internal/auth/token"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/platform/config"
	"lefit/backend/internal/platform/ratelimit"
	"lefit/backend/internal/privacy"
	"lefit/backend/internal/terms"
	"lefit/backend/internal/user/model"
	"lefit/backend/internal/user/repository"
)

func TestProjection(t *testing.T) {
	row, err := filterRow(`{"id":9007199254740993,"cards":[{"origin":"rule","internal_prompt":"omit","accessToken":"omit","signed_url":"omit"}]}`)
	require.NoError(t, err)
	require.NotContains(t, row, "omit")
	require.Contains(t, row, "9007199254740993")
	require.Contains(t, row, "rule")
	for _, p := range sections {
		for _, blocked := range []string{"password", "token", "secret", "object_key", "thread_id", "prompt", "digest", "url"} {
			require.NotContains(t, p.columns, blocked)
		}
		require.Equal(t, 1, strings.Count(p.owner, "?"))
	}
}
func seed(t *testing.T, db *gorm.DB, id uint64) {
	// All private roots and every child edge, using distinct IDs per owner.
	for _, sql := range []string{
		"user_profiles(user_id,gender,birth_year,height_cm,current_weight_kg,experience_level,goal,weekly_training_days,session_duration_min) VALUES(@,'unknown',1990,170,60,'beginner','general',3,30)",
		"user_body_metrics(id,user_id,recorded_at) VALUES(@,@,NOW())",
		"user_conditions(user_id,body_part,description) VALUES(@,'test','fixture')",
		"daily_states(user_id,state_date,answers,food_version,version,updated_at) VALUES(@,CURDATE(),'{}',1,1,NOW())",
		"files(id,owner_user_id,object_key,original_name,mime_type,size_bytes,purpose) VALUES(@,@,'lab/@/private/test','test','image/png',50,'food_image')",
		"files(id,owner_user_id,parent_file_id,object_key,original_name,mime_type,size_bytes,purpose,variant) VALUES(@+100000,@,@,'lab/@/sticker','test','image/png',50,'food_sticker','sticker')",
		"chat_sessions(id,user_id,thread_id) VALUES(@,@,UUID())",
		"chat_messages(id,message_id,session_id,user_id,role,content,status,image_file_id,structured_result) VALUES(@,UUID(),@,@,'assistant','fixture','completed',@,'{\"origin\":\"ai_generated\"}')",
		"chat_message_sources(message_id,source_type,source_id) VALUES(@,'public','sample')",
		"training_plans(id,user_id,assistant_message_id,goal,experience_level,weekly_training_days,session_duration_min,cycle_weeks,split_type,plan_json) VALUES(@,@,UUID(),'general','beginner',3,30,2,'full','{}')",
		"training_cycles(id,user_id,plan_id,start_date,end_date,weekdays,minutes) VALUES(@,@,@,'2026-12-01','2026-12-12','[]',30)",
		"workouts(id,user_id,start_key,plan_id,title,training_date,started_at,status,version) VALUES(@,@,UUID(),@,'fixture',CURDATE(),NOW(),'finished',1)",
		"cycle_slots(cycle_id,week_no,day_index,focus,version,scheduled,state,targets,workout_id) VALUES(@,1,1,'test',1,'2026-12-01','started','[]',@)",
		"cycle_events(cycle_id,action,version,proposal,created_at) VALUES(@,'test',1,'{}',NOW())",
		"workout_moves(id,workout_id,name,rest_seconds) VALUES(@,@,'fixture',30)",
		"workout_sets(move_id,status,pose_session_id,pose_set_index) VALUES(@,'completed',@,1)",
		"workout_revisions(workout_id,version,snapshot) VALUES(@,1,'{}')",
		"pose_sessions(id,user_id,action_type,view_angle,rule_version,started_at,workout_id,move_id) VALUES(@,@,'squat','side',1,NOW(),@,@)",
		"pose_session_sets(session_id,set_index) VALUES(@,1)",
		"pose_rep_events(session_id,set_index,rep_index,min_angle,duration_ms,issue_codes) VALUES(@,1,1,30,1000,'[]')",
		"pose_issue_events(session_id,code,severity,started_at_ms,duration_frames,set_index) VALUES(@,'test','low',1,1,1)",
		"pose_event_batches(session_id,seq,set_index,payload_sha256) VALUES(@,1,1,'test')",
		"pose_reports(session_id,stats_json,data_status) VALUES(@,'{}','complete')",
		"food_checkins(id,user_id,request_id,meal,occurred_at,checkin_date,total_calories_min,total_calories_max,original_file_id) VALUES(@,@,UUID(),'lunch',NOW(),CURDATE(),1,2,@)",
		"food_checkin_items(checkin_id,item_key,item_name,category,source,sticker_file_id) VALUES(@,'test','fixture','food','recognition',@+100000)",
		"food_previews(file_id,user_id,session_id) VALUES(@,@,UUID())",
		"journal_pages(id,user_id,journal_date,body,draft,mood,theme,version) VALUES(@,@,CURDATE(),'fixture','draft','ok','plain',1)",
		"journal_layers(page_id,layer_id,checkin_id,file_id,style,content,x,y,scale,rotation,z_index) VALUES(@,'1',@,@,'photo','fixture',0,0,1,0,1)",
		"journal_polishes(user_id,journal_date,digest,result) VALUES(@,CURDATE(),'fixture','sample')",
		"memory_settings(user_id) VALUES(@)",
		"memories(user_id,consent,source,source_id,date_from,date_to,content) VALUES(@,1,'preference','test',CURDATE(),CURDATE(),'fixture')",
		"privacy_events(user_id,purpose,version,action) VALUES(@,'health','2026-12-18.22','grant')",
	} {
		require.NoError(t, db.Exec("INSERT INTO "+strings.ReplaceAll(sql, "@", fmt.Sprint(id))).Error, strings.Split(sql, "(")[0])
	}
}

func TestRightsLab(t *testing.T) {
	if os.Getenv("LEFIT_PHASE24_LAB") != "1" {
		t.Skip("dedicated phase24_test and Redis only")
	}
	const dsn = "root@tcp(127.0.0.1:34964)/"
	const options = "?parseTime=true&loc=Asia%2FShanghai"
	db, err := gorm.Open(mysql.Open(dsn+"phase24_test"+options), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	ctx := context.Background()
	cache := redis.NewClient(&redis.Options{Addr: "127.0.0.1:34965", DB: 1})
	defer cache.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	users := repository.New(db)
	jwt := token.NewManager(uuid.NewString(), time.Hour)
	svc := service.New(users, refresh.New(db), jwt, time.Hour, 4, log)
	h := handler.New(svc, time.Hour, false, "")
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.ErrorHandler(log), middleware.CSRFProtection([]string{"http://127.0.0.1:34942"}))
	auth.RegisterPublicSite(r, config.SiteConfig{Email: "help@example.invalid"}, log)
	auth.RegisterRoutes(r, h)
	g := r.Group("/api/v1", middleware.Auth(jwt, users))
	failures := 1
	signed := true
	objects := map[string]int{"A": 3, "B": 2, "public": 1}
	s := &Service{DB: db, Redis: cache, Namespace: "lab", ClearCookie: h.ClearSessionCookie,
		Purge: func(_ context.Context, _ uint64, threads []string) error { require.Len(t, threads, 1); return nil },
		Sweep: func(context.Context, string, uint64) error {
			if failures > 0 {
				failures--
				return errors.New("sensitive detail")
			}
			objects["A"] = 0
			if signed {
				objects["A"]++
			}
			return nil
		}}
	s.Register(g, g.Group("/admin"), ratelimit.New(cache))
	auth.RegisterConfirmations(g, db)
	privacy.Register(g, db, func(context.Context, uint64) {})
	pass := "synthetic-only-24"
	create := func(role string) (*model.User, *dto.LoginResult) {
		hash, _ := password.Hash(pass, 4)
		name := "u" + strings.ReplaceAll(uuid.NewString(), "-", "")[:14]
		u := &model.User{Username: name, Email: name + "@example.invalid", PasswordHash: hash, Status: 1}
		require.NoError(t, users.CreateWithRole(ctx, u, role))
		require.NoError(t, terms.Save(db, u.ID, terms.Current()))
		login, e := svc.Login(ctx, dto.LoginRequest{UsernameOrEmail: name, Password: pass})
		require.NoError(t, e)
		return u, login
	}
	a, la := create("USER")
	b, lb := create("USER")
	_, admin := create("ADMIN")
	for _, u := range []*model.User{a, b} {
		seed(t, db, u.ID)
		require.NoError(t, cache.Set(ctx, fmt.Sprintf("lefit:cache:profile:ai-context:v1:%d", u.ID), "fixture", time.Hour).Err())
	}
	count := func(q string, args ...any) int {
		var n int
		require.NoError(t, db.Raw("SELECT COUNT(*) FROM "+q, args...).Scan(&n).Error)
		return n
	}
	require.NoError(t, db.Exec("INSERT INTO equipment_categories(name) VALUES(?)", uuid.NewString()).Error)
	public := count("equipment_categories")
	var snapshot []byte
	args := []string{"--no-defaults", "-uroot", "-h", "127.0.0.1", "-P34964"}
	if os.Getenv("LEFIT_RIGHTS_RESTORE") == "1" {
		snapshot, err = exec.Command("mysqldump", append(args, "--single-transaction", "--hex-blob", "--set-gtid-purged=OFF", "phase24_test")...).Output()
		require.NoError(t, err)
	}

	request := func(l *dto.LoginResult, method, path, body string) (int, string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+l.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	call := func(l *dto.LoginResult, method, path, body string, want int) string {
		status, result := request(l, method, path, body)
		require.Equal(t, want, status, path)
		return result
	}
	data := func(raw string) map[string]any {
		var out struct{ Data map[string]any }
		require.NoError(t, json.Unmarshal([]byte(raw), &out))
		return out.Data
	}
	command := func(action string, id uint64) string {
		return fmt.Sprintf(`{"action":%q,"confirm":%q,"password":%q,"id":%d}`, action, action, pass, id)
	}
	const actions = "rights/actions"
	call(admin, "POST", actions, command("close", 0), 403)
	limited, session := create("USER")
	for range 5 {
		call(session, "POST", actions, `{"action":"export","confirm":"export","password":"bad"}`, 401)
	}
	call(session, "POST", actions, command("export", 0), 429)
	_, err = repository.NewAdmin(db).SetStatusWithAudit(ctx, admin.User.ID, limited.ID, 0, "disable", "{}")
	require.NoError(t, err)
	require.Zero(t, count("rights_jobs WHERE owner=?", limited.ID))
	require.Equal(t, 1, count("users WHERE id=? AND status=0", limited.ID))
	call(la, "POST", actions, `{"action":"close","confirm":"close","password":"bad"}`, 401)
	call(lb, "POST", actions, `{"action":"close","confirm":"close","user_id":2}`, 400)
	body := `{"kind":"appeal","body":"fixture24"}`
	tid := int(data(call(la, "POST", "rights/tickets", body, 200))["id"].(float64))
	call(la, "POST", "rights/tickets", body, 409)
	require.NotContains(t, call(lb, "GET", "rights", "", 200), "fixture24")
	call(lb, "POST", "rights/tickets", `{"kind":"report","body":"privateB"}`, 200)
	path := fmt.Sprintf("admin/rights/%d", tid)
	call(lb, "POST", path, `{"action":"accept"}`, 403)
	call(admin, "GET", "admin/rights", "", 200)
	call(admin, "POST", path, `{"action":"answer","reply":"ok"}`, 409)
	call(admin, "POST", path, `{"action":"accept"}`, 200)
	call(admin, "POST", path, `{"action":"answer","reply":"ok"}`, 200)
	require.Contains(t, call(la, "GET", "rights", "", 200), "answered")
	require.Equal(t, 2, count("admin_audit_logs WHERE target_type='rights' AND target_id=? AND action IN ('rights.answer','rights.accept')", tid))
	grant := data(call(la, "POST", actions, command("export", 0), 200))["receipt"]
	download := fmt.Sprintf(`{"receipt":%q}`, grant)
	call(lb, "POST", "rights/download", download, 409)
	raw := call(la, "POST", "rights/download", download, 200)
	for _, item := range []string{b.Email, "privateB", "token_hash", "password_hash", "thread_id", "object_key"} {
		require.NotContains(t, raw, item)
	}
	require.Contains(t, raw, "ai_generated")
	records := data(raw)["records"].(map[string]any)
	for _, p := range sections {
		require.NotEmpty(t, records[p.name], p.name)
	}
	t.Logf("export sections=%d", len(records))
	require.NoError(t, db.Exec("UPDATE rights_exports SET expires_at=NOW() WHERE user_id=?", a.ID).Error)
	call(la, "POST", "rights/download", download, 409)
	call(lb, "POST", actions, command("metric", a.ID), 409)
	call(la, "POST", actions, command("metric", a.ID), 200)
	var rev uint64
	require.NoError(t, db.Raw("SELECT MAX(id) FROM privacy_events WHERE user_id=?", a.ID).Scan(&rev).Error)
	require.NoError(t, privacy.Change(db, a.ID, privacy.Decision{Purpose: "health", Action: "withdraw", Version: privacy.Version, Revision: &rev}))
	require.Equal(t, 1, count("workouts WHERE user_id=?", a.ID))
	require.Equal(t, 1, count("user_body_metrics WHERE user_id=?", b.ID))
	if os.Getenv("LEFIT_RIGHTS_BROWSER") == "1" {
		srv := httptest.NewServer(r)
		defer srv.Close()
		for _, width := range []string{"1366", "390"} {
			u, _ := create("USER")
			cmd := exec.Command("node", "scripts/rights-desktop.cjs", srv.URL, u.Username, width, admin.User.Username)
			cmd.Dir = "../../../frontend"
			out, e := cmd.CombinedOutput()
			t.Log(string(out))
			require.NoError(t, e)
		}
	}
	frozen, e := privacy.Bind(ctx, db, a.ID)
	require.NoError(t, e)
	result := make(chan int, 2)
	for range 2 {
		go func() { status, _ := request(la, "POST", actions, command("close", 0)); result <- status }()
	}
	codes := []int{<-result, <-result}
	require.Contains(t, codes, 200)
	require.NotEqual(t, codes[0], codes[1])
	require.NotContains(t, codes, 429)
	call(la, "GET", "rights", "", 401)
	_, err = svc.Refresh(ctx, la.RefreshToken)
	require.Error(t, err)
	require.Error(t, privacy.Check(frozen))
	require.Error(t, db.Exec("INSERT INTO chat_sessions(user_id,thread_id) VALUES(?,UUID())", a.ID).Error)
	require.Equal(t, 1, count("rights_jobs WHERE owner=?", a.ID))
	for _, p := range sections {
		require.Zero(t, count(p.name+" WHERE "+p.owner, a.ID), p.name)
		require.Positive(t, count(p.name+" WHERE "+p.owner, b.ID), p.name)
	}
	for _, table := range []string{"refresh_tokens", "food_previews", "rights_exports"} {
		require.Zero(t, count(table+" WHERE user_id=?", a.ID))
	}
	require.Equal(t, public, count("equipment_categories"))
	if snapshot != nil {
		name := "phase24_restore_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		require.NoError(t, db.Exec("CREATE DATABASE "+name).Error)
		restore := exec.Command("mysql", append(args, name)...)
		restore.Stdin = bytes.NewReader(snapshot)
		require.NoError(t, restore.Run())
		offline, e := gorm.Open(mysql.Open(dsn+name+options), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		require.NoError(t, e)
		var receipt string
		require.NoError(t, db.Raw("SELECT receipt FROM rights_jobs WHERE owner=?", a.ID).Scan(&receipt).Error)
		require.NotEmpty(t, receipt)
		require.NoError(t, offline.Transaction(func(tx *gorm.DB) error {
			if _, e := owner(tx, a.ID); e != nil {
				return e
			}
			return s.close(tx, a.ID, receipt)
		}))
		old := repository.New(offline)
		_, e = old.FindByID(ctx, a.ID)
		require.ErrorIs(t, e, repository.ErrNotFound)
		_, e = old.FindByID(ctx, b.ID)
		require.NoError(t, e)
		var n int64
		require.NoError(t, offline.Table("refresh_tokens").Where("user_id=?", a.ID).Count(&n).Error)
		require.Zero(t, n)
		t.Log("offline snapshot replay: A absent, refresh=0, B present")
	}
	if os.Getenv("LEFIT_RIGHTS_BROWSER") == "1" {
		return
	}
	// Other synthetic fixture jobs are outside this run.
	require.NoError(t, db.Exec("UPDATE rights_jobs SET due=DATE_ADD(NOW(),INTERVAL 1 DAY) WHERE owner<>?", a.ID).Error)
	require.NoError(t, s.step(ctx))
	require.NoError(t, s.step(ctx))
	var j Job
	require.NoError(t, db.Raw("SELECT * FROM rights_jobs WHERE owner=?", a.ID).Scan(&j).Error)
	require.Equal(t, "objects_unverified", j.LastError)
	call(admin, "POST", fmt.Sprintf("admin/rights/%d", j.ID), `{"action":"retry"}`, 200)
	restart := *s
	require.NoError(t, restart.step(ctx))
	require.NoError(t, restart.step(ctx))
	require.Equal(t, 1, objects["A"])
	signed = false
	require.NoError(t, db.Exec("UPDATE rights_jobs SET rescan_at=NOW(),due=NOW() WHERE owner=?", a.ID).Error)
	for range 2 {
		require.NoError(t, restart.step(ctx))
	}
	require.Equal(t, 1, count("rights_jobs WHERE owner=? AND stage='review' AND JSON_LENGTH(threads)=0", a.ID))
	require.Equal(t, map[string]int{"A": 0, "B": 2, "public": 1}, objects)
	for i, id := range []uint64{a.ID, b.ID} {
		require.EqualValues(t, i, cache.Exists(ctx, fmt.Sprintf("lefit:cache:profile:ai-context:v1:%d", id)).Val())
	}
	call(admin, "POST", fmt.Sprintf("admin/rights/%d", j.ID), `{"action":"review"}`, 200)
	require.Contains(t, call(admin, "POST", "admin/rights/lookup", fmt.Sprintf(`{"receipt":%q}`, j.Receipt), 200), "reviewed")
	other, sessionOther := create("USER")
	seed(t, db, other.ID)
	require.NoError(t, db.Raw("SELECT MAX(id) FROM privacy_events WHERE user_id=?", other.ID).Scan(&rev).Error)
	require.NoError(t, privacy.Change(db, other.ID, privacy.Decision{Purpose: "health", Action: "withdraw", Version: privacy.Version, Revision: &rev}))
	call(sessionOther, "POST", actions, `{"action":"clear","confirm":"clear","password":"bad"}`, 401)
	require.Equal(t, 1, count("memories WHERE user_id=? AND deleted=0 AND content<>''", other.ID))
	call(sessionOther, "POST", actions, command("clear", 0), 200)
	require.Equal(t, 1, count("memories WHERE user_id=? AND deleted=1 AND content='' AND state='pending'", other.ID))
	require.Equal(t, 1, count("workouts WHERE user_id=?", other.ID))
	t.Logf("double close=%v, A private sections=0, B retained=%d, public categories=%d", codes, len(sections), public)
}
