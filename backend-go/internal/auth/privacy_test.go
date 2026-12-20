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
	"lefit/backend/internal/auth/handler"
	refreshrepo "lefit/backend/internal/auth/repository"
	"lefit/backend/internal/auth/service"
	"lefit/backend/internal/auth/token"
	"lefit/backend/internal/checkin"
	ch "lefit/backend/internal/checkin/handler"
	cr "lefit/backend/internal/checkin/repository"
	cs "lefit/backend/internal/checkin/service"
	"lefit/backend/internal/journal"
	"lefit/backend/internal/memory"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/privacy"
	"lefit/backend/internal/profile"
	ph "lefit/backend/internal/profile/handler"
	pr "lefit/backend/internal/profile/repository"
	ps "lefit/backend/internal/profile/service"
	"lefit/backend/internal/terms"
	userhandler "lefit/backend/internal/user/handler"
	"lefit/backend/internal/user/model"
	userrepo "lefit/backend/internal/user/repository"
)

func TestPrivacyMySQL(t *testing.T) {
	dsn := os.Getenv("LEFIT_PHASE22_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated database only")
	}
	require.Regexp(t, `@tcp\(127\.0\.0\.1:[0-9]+\)/phase22_blank\?`, dsn)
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
	memory.New(db, nil).WithPrivacy().Register(group)
	checkin.RegisterRoutes(group, ch.New(cs.New(cr.New(db), nil, nil, profiles, cs.Options{}, log)))
	journal.Register(group, db, nil)
	for _, path := range []string{"/pose/sessions", "/chat/sessions/:id/messages", "/files/presign"} {
		group.POST(path, func(c *gin.Context) { c.Status(204) })
	}
	base := fmt.Sprintf("p%d", time.Now().UnixNano())
	pass := "synthetic-local-22"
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
	call(admin, "GET", "privacy", nil, 403)
	call(b, "GET", "profile", nil, 403)
	call(a, "GET", "profile", nil, 403)
	call(a, "POST", "memories", gin.H{"action": "enable", "consent": 0}, 403)
	call(a, "POST", "privacy", gin.H{"user_id": uid}, 400)
	change := func(p, action, version string, rev uint64, want int) privacy.State {
		t.Helper()
		data := call(a, "POST", "privacy", gin.H{"purpose": p, "action": action, "version": version, "revision": rev}, want)
		var s privacy.State
		if want == 200 {
			require.NoError(t, json.Unmarshal(data, &s))
		}
		return s
	}
	const v = privacy.Version
	s := change("health", "deny", v, 0, 200)
	require.Equal(t, s.Revision, change("health", "deny", v, 0, 200).Revision)
	s = change("ai", "deny", v, s.Revision, 200)
	call(a, "POST", "chat/sessions/1/messages", nil, 403)
	manual := gin.H{
		"request_id": uuid.NewString(), "meal": "dinner", "occurred_at": time.Now().Add(-time.Minute),
		"items": []gin.H{{"name": "水", "category": "food", "portion_value": 1, "portion_unit": "杯", "calories_min": 0, "calories_max": 0}},
	}
	for range 2 {
		call(a, "POST", "food/checkins/manual", manual, 200)
	}
	var saved int64
	require.NoError(t, db.Table("food_checkins").Where("user_id=? AND original_file_id IS NULL", uid).Count(&saved).Error)
	require.EqualValues(t, 1, saved)
	change("health", "grant", "old", s.Revision, 409)
	stale := s.Revision
	s = change("health", "grant", v, stale, 200)
	call(a, "GET", "profile", nil, 200)
	call(a, "PUT", "profile", gin.H{}, 400)
	call(a, "POST", "pose/sessions", nil, 204)
	call(a, "POST", "chat/sessions/1/messages", nil, 403)
	s = change("ai", "grant", v, s.Revision, 200)
	s = change("memory", "grant", v, s.Revision, 200)
	call(a, "POST", "memories", gin.H{"action": "save", "consent": 1, "source": "feedback", "token": "a306d7b4-b870-4dfa-8027-30a855c8cc4b", "text": "fixture", "date": time.Now().Format(time.DateOnly)}, 200)
	require.NoError(t, db.Exec("UPDATE memories SET state='running' WHERE user_id=?", uid).Error)
	loc, err := privacy.Locate(db, uid)
	require.NoError(t, err)
	require.Len(t, loc.MemoryIDs, 1)
	old, err := privacy.Bind(ctx, db, uid)
	require.NoError(t, err)
	s = change("health", "withdraw", v, s.Revision, 200)
	require.False(t, s.Allowed["memory"])
	require.ErrorIs(t, privacy.Check(old), privacy.Changed)
	result := db.Table("memories").Scopes(privacy.Fence(old)).Where("user_id=?", uid).Update("state", "ready")
	require.NoError(t, result.Error)
	require.Zero(t, result.RowsAffected)
	require.Zero(t, db.Exec("UPDATE memories SET state='ready' WHERE user_id=? AND consent=1 AND state='running'", uid).RowsAffected)
	var n int64
	require.NoError(t, db.Table("memories").Where("user_id=? AND consent=2 AND state='pending' AND content<>''", uid).Count(&n).Error)
	require.EqualValues(t, 1, n)
	change("health", "grant", v, stale, 409)
	s = change("ai", "withdraw", v, s.Revision, 200)
	require.False(t, s.Allowed["ai"])
	call(a, "GET", "profile", nil, 403)
	call(a, "POST", "chat/sessions/1/messages", nil, 403)
	call(a, "POST", "files/presign", nil, 403)
	call(a, "POST", "food/recognitions", nil, 403)
	// Phase 24 requires password verification, including after withdrawal.
	// TestRightsLab exercises the replacement endpoint with active credentials.
	call(a, "POST", "memories", gin.H{"action": "clear", "consent": 2}, 403)
	require.NoError(t, db.Table("memories").Where("user_id=? AND deleted=0 AND content<>''", uid).Count(&n).Error)
	require.EqualValues(t, 1, n)
	require.JSONEq(t, "[]", string(call(b, "GET", "privacy/history", nil, 200)))
	call(a, "GET", "privacy/history", nil, 200)
	call(a, "GET", "food/summary?date=2026-12-18", nil, 200)
	if os.Getenv("LEFIT_PRIVACY_BROWSER") == "1" {
		srv := httptest.NewServer(r)
		defer srv.Close()
		cmd := exec.Command("node", "scripts/privacy-desktop.cjs", srv.URL, base+"b")
		cmd.Dir = "../../../frontend"
		out, err := cmd.CombinedOutput()
		t.Log(string(out))
		require.NoError(t, err)
	}
}
