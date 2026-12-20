package auth

import (
	"bytes"
	"context"
	"encoding/json"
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
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"lefit/backend/internal/ai"
	"lefit/backend/internal/auth/handler"
	refreshrepo "lefit/backend/internal/auth/repository"
	"lefit/backend/internal/auth/service"
	"lefit/backend/internal/auth/token"
	"lefit/backend/internal/chat"
	chatHandler "lefit/backend/internal/chat/handler"
	chatRepo "lefit/backend/internal/chat/repository"
	chatService "lefit/backend/internal/chat/service"
	"lefit/backend/internal/checkin"
	ch "lefit/backend/internal/checkin/handler"
	cr "lefit/backend/internal/checkin/repository"
	cs "lefit/backend/internal/checkin/service"
	"lefit/backend/internal/journal"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/plan"
	planHandler "lefit/backend/internal/plan/handler"
	planRepo "lefit/backend/internal/plan/repository"
	planService "lefit/backend/internal/plan/service"
	"lefit/backend/internal/privacy"
	"lefit/backend/internal/profile"
	ph "lefit/backend/internal/profile/handler"
	pr "lefit/backend/internal/profile/repository"
	ps "lefit/backend/internal/profile/service"
	"lefit/backend/internal/terms"
	userhandler "lefit/backend/internal/user/handler"
	"lefit/backend/internal/user/model"
	userrepo "lefit/backend/internal/user/repository"
	"lefit/backend/internal/workout"
	"sync/atomic"
)

type safetyFixture struct {
	*ai.Client
	calls   atomic.Int32
	deleted chan string
}

func (f *safetyFixture) DeleteThread(_ context.Context, threadID, _ string) error {
	f.deleted <- threadID
	return nil
}

func (f *safetyFixture) StreamChat(ctx context.Context, req ai.StreamRequest, emit func(ai.Event) error) error {
	if !privacy.Allowed(ctx, "health", "ai") {
		return fmt.Errorf("missing grant")
	}
	f.calls.Add(1)
	answer := "先核对动作幅度。"
	result := gin.H{"content": answer, "intent": "general", "origin": "ai_generated", "review_version": "23.1"}
	if req.Question == "尾段测试" {
		result["content"] = answer + "CANARY忍痛继续练"
	}
	if req.Question == "卡片测试" {
		result["structured"] = gin.H{"items": []any{gin.H{"basis": "CANARY注射"}}}
	}
	switch req.Question {
	case "计划预览", "过期计划":
		result["intent"] = "training_plan"
		result["structured"] = gin.H{"schema_version": "1.0", "cycle_weeks": 2, "split_type": "全身", "days": []any{gin.H{"day_index": 1, "focus": "力量", "exercises": []any{gin.H{"name": "深蹲", "sets": 2, "rest_seconds": 60, "reps": "8"}}}}, "cautions": []any{}, "progression": "先复核"}
	case "营养目标":
		result["intent"] = "nutrition"
		result["structured"] = gin.H{"items": []any{}, "assumptions": []any{}, "mode": "planning", "plan": gin.H{"daily_calories_target_kcal": 1900, "daily_protein_target_g": 90, "meal_distribution": []any{}, "calculation": []any{}}}
	}
	events := []struct {
		name string
		data gin.H
	}{
		{"meta", gin.H{"selected_agent": result["intent"]}},
		{"delta", gin.H{"content": answer}},
		{"delta", gin.H{"content": strings.TrimPrefix(result["content"].(string), answer)}},
		{"result", result}, {"done", gin.H{"finish_reason": "completed"}},
	}
	for _, e := range events {
		raw, _ := json.Marshal(e.data)
		if err := emit(ai.Event{Name: e.name, Data: raw}); err != nil {
			return err
		}
	}
	return nil
}
func (f *safetyFixture) PolishJournal(context.Context, string, ai.JournalFacts) (string, error) {
	return "合成润色文案", nil
}
func TestSafetyMySQL(t *testing.T) {
	t.Setenv("LEFIT_AI_DISABLED", "title,summary")
	dsn := os.Getenv("LEFIT_PHASE23_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated database only")
	}
	require.Regexp(t, `@tcp\(127\.0\.0\.1:[0-9]+\)/phase23_upgrade\?`, dsn)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	pool, _ := db.DB()
	defer pool.Close()
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	users := userrepo.New(db)
	tokens := token.NewManager(strings.Repeat("x", 32), time.Hour)
	svc := service.New(users, refreshrepo.New(db), tokens, time.Hour, bcrypt.MinCost, log)
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.ErrorHandler(log), middleware.CSRFProtection([]string{"http://127.0.0.1:34942"}))
	RegisterPublicSite(r, fixtureSite(), log)
	RegisterRoutes(r, handler.New(svc, time.Hour, false, ""))
	group := r.Group("/api/v1", middleware.Auth(tokens, users))
	group.GET("/users/me", userhandler.New().Me)
	RegisterConfirmations(group, db)
	profiles := ps.New(pr.New(db), log)
	privacy.Register(group, db, profiles.InvalidateAIContext)
	profile.RegisterRoutes(group, ph.New(profiles))
	client := &safetyFixture{deleted: make(chan string, 1)}
	plans := planService.New(planRepo.New(db), pr.New(db), log)
	plan.RegisterRoutes(group, planHandler.New(plans))
	workout.Register(group, workout.New(db, plans, profiles.InvalidateAIContext))
	chat.RegisterRoutes(group, chatHandler.New(chatService.New(chatRepo.New(db), client, log).WithPlanSaver(plans)))
	checkin.RegisterRoutes(group, ch.New(cs.New(cr.New(db), nil, nil, profiles, cs.Options{}, log)))
	journal.Register(group, db, client)
	base := fmt.Sprintf("p%d", time.Now().UnixNano())
	pass := "synthetic-local-23"
	hash, _ := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.MinCost)
	call := func(bearer, method, path string, data any, want int) json.RawMessage {
		t.Helper()
		raw, _ := json.Marshal(data)
		req := httptest.NewRequest(method, "/api/v1/"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://127.0.0.1:34942")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, want, w.Code, path)
		require.NotEmpty(t, w.Header().Get("X-Request-ID"))
		var out struct{ Data json.RawMessage }
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out.Data
	}
	makeUser := func(suffix, role string) (uint64, string) {
		name := base + suffix
		u := &model.User{Username: name, Email: name + "@example.invalid", PasswordHash: string(hash), Status: model.StatusActive}
		require.NoError(t, users.CreateWithRole(ctx, u, role))
		require.NoError(t, terms.Save(db, u.ID, terms.Current()))
		raw := call("", "POST", "auth/login", gin.H{"usernameOrEmail": name, "password": pass}, 200)
		var x struct {
			Token string `json:"access_token"`
		}
		require.NoError(t, json.Unmarshal(raw, &x))
		require.NotEmpty(t, x.Token)
		return u.ID, x.Token
	}
	uid, a := makeUser("a", "USER")
	_, b := makeUser("b", "USER")
	_, admin := makeUser("admin", "ADMIN")
	call(admin, "GET", "chat/sessions", nil, 403)
	call(a, "POST", "chat/sessions", nil, 403)
	var state privacy.State
	for _, p := range []string{"health", "ai", "photo", "vision"} {
		require.NoError(t, json.Unmarshal(call(a, "POST", "privacy", gin.H{"purpose": p, "action": "grant", "version": privacy.Version, "revision": state.Revision}, 200), &state))
	}
	var data struct{ Session struct{ ID uint64 } }
	require.NoError(t, json.Unmarshal(call(a, "POST", "chat/sessions", nil, 200), &data))
	session := data.Session
	path := fmt.Sprintf("chat/sessions/%d/messages", session.ID)
	call(b, "GET", path, nil, 404)
	if os.Getenv("LEFIT_SAFETY_BROWSER") == "1" {
		srv := httptest.NewServer(r)
		defer srv.Close()
		cmd := exec.Command("node", "scripts/safety-desktop.cjs", srv.URL, base+"a", fmt.Sprint(session.ID))
		cmd.Dir = "../../../frontend"
		out, err := cmd.CombinedOutput()
		t.Log(string(out))
		require.NoError(t, err)
		require.EqualValues(t, 6, client.calls.Load())
		var n int
		require.NoError(t, db.Raw("SELECT COUNT(*) FROM chat_messages WHERE user_id=? AND role='assistant' AND status='failed' AND content='' AND structured_result IS NULL AND plan_id IS NULL", uid).Scan(&n).Error)
		require.Equal(t, 4, n)
		require.NoError(t, db.Raw("SELECT COUNT(*) FROM chat_messages WHERE user_id=? AND (content LIKE '%CANARY%' OR content LIKE '%胸痛%' OR structured_result LIKE '%CANARY%')", uid).Scan(&n).Error)
		require.Zero(t, n)
	}
	call(a, "PUT", "profile", gin.H{"gender": "other", "birth_year": 2000, "height_cm": 170, "current_weight_kg": 60, "experience_level": "beginner", "goal": "maintain", "weekly_training_days": 2, "session_duration_min": 30}, 200)
	call(a, "PUT", "profile/injury-status", gin.H{"status": "none"}, 200)
	for _, q := range []string{"计划预览", "过期计划", "营养目标"} {
		req := gin.H{"message_id": uuid.NewString(), "content": q}
		call(a, "POST", path, req, 200)
		call(a, "POST", path, req, 200)
		var reply struct {
			MessageID string
			PlanID    uint64
			Status    string
		}
		require.NoError(t, db.Raw("SELECT message_id,plan_id,status FROM chat_messages WHERE user_id=? AND role='assistant' ORDER BY id DESC LIMIT 1", uid).Scan(&reply).Error)
		require.Equal(t, "completed", reply.Status)
		if q == "营养目标" {
			body := gin.H{"message_id": reply.MessageID, "confirmed": true, "daily_calorie_target_kcal": 1900, "daily_protein_target_g": 90}
			require.Contains(t, string(call(a, "PUT", "profile/targets", body, 200)), "ai_generated")
			body["daily_calorie_target_kcal"] = 1800
			call(a, "PUT", "profile/targets", body, 400)
			continue
		}
		require.Positive(t, reply.PlanID)
		var status string
		require.NoError(t, db.Raw("SELECT status FROM training_plans WHERE id=?", reply.PlanID).Scan(&status).Error)
		require.Equal(t, "generated", status)
		adopt := fmt.Sprintf("training-plans/%d/adopt", reply.PlanID)
		if q == "计划预览" {
			// Simulate a legacy preview before restoring its reviewed parent.
			require.NoError(t, db.Exec("UPDATE chat_messages SET structured_result=JSON_REMOVE(structured_result,'$.review_version') WHERE user_id=? AND message_id=?", uid, reply.MessageID).Error)
			call(a, "POST", adopt, nil, 400)
			require.NoError(t, db.Exec("UPDATE chat_messages SET structured_result=JSON_SET(structured_result,'$.review_version','23.1') WHERE user_id=? AND message_id=?", uid, reply.MessageID).Error)
			call(a, "POST", adopt, nil, 200)
			call(a, "POST", adopt, nil, 200)
		} else {
			call(a, "PUT", "profile/injury-status", gin.H{"status": "unconfirmed"}, 200)
			call(a, "POST", adopt, nil, 400)
		}
	}
	date := time.Now().Format(time.DateOnly)
	page := "food/journal/" + date
	draft := call(a, "POST", page+"/polish", gin.H{"note": "好天气", "version": 0}, 200)
	require.Contains(t, string(draft), "合成润色文案")
	call(a, "PUT", page, gin.H{"version": 0, "body": "手写原文", "draft": "合成润色文案", "theme": "linen", "layers": []any{}}, 200)
	saved := string(call(a, "GET", page, nil, 200))
	require.Contains(t, saved, "手写原文")
	require.Contains(t, saved, "ai_generated")
	if os.Getenv("LEFIT_SAFETY_BROWSER") == "1" {
		require.EqualValues(t, 9, client.calls.Load())
		srv := httptest.NewServer(r)
		defer srv.Close()
		cmd := exec.Command("node", "scripts/safety-desktop.cjs", srv.URL, base+"a", fmt.Sprint(session.ID), "cards")
		cmd.Dir = "../../../frontend"
		out, err := cmd.CombinedOutput()
		t.Log(string(out))
		require.NoError(t, err)
	}
	t.Setenv("LEFIT_AI_DISABLED", "chat,vision,pose,journal,title,summary")
	call(a, "POST", path, gin.H{"message_id": uuid.NewString(), "content": "你好"}, 409)
	call(a, "GET", path, nil, 200)
	call(a, "POST", page+"/polish", gin.H{"note": "好天气", "version": 1}, 409)
	call(a, "POST", "food/checkins/manual", gin.H{"request_id": uuid.NewString(), "occurred_at": time.Now(), "meal": "lunch", "items": []gin.H{{"category": "food", "name": "米饭", "portion_value": 1, "portion_unit": "碗", "calories_min": 120, "calories_max": 160}}}, 200)
	call(a, "POST", "workouts", gin.H{"key": uuid.NewString()}, 200)
	call(a, "DELETE", fmt.Sprintf("chat/sessions/%d", session.ID), nil, 200)
	call(a, "GET", path, nil, 404)
	select {
	case id := <-client.deleted:
		require.NotEmpty(t, id)
	case <-time.After(2 * time.Second):
		t.Fatal("missing cleanup request")
	}
	if os.Getenv("LEFIT_SAFETY_BROWSER") == "1" {
		require.EqualValues(t, 9, client.calls.Load())
	}
	for _, table := range []string{"food_checkins", "workouts"} {
		var count int64
		require.NoError(t, db.Table(table).Where("user_id=?", uid).Count(&count).Error)
		require.EqualValues(t, 1, count)
	}
}
