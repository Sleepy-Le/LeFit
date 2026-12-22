package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"lefit/backend/internal/privacy"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"lefit/backend/internal/auth/handler"
	refreshrepo "lefit/backend/internal/auth/repository"
	"lefit/backend/internal/auth/service"
	"lefit/backend/internal/auth/token"
	"lefit/backend/internal/memory"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/platform/config"
	"lefit/backend/internal/pose"
	posehandler "lefit/backend/internal/pose/handler"
	poserepo "lefit/backend/internal/pose/repository"
	poseservice "lefit/backend/internal/pose/service"
	"lefit/backend/internal/terms"
	userhandler "lefit/backend/internal/user/handler"
	"lefit/backend/internal/user/model"
	userrepo "lefit/backend/internal/user/repository"
	userservice "lefit/backend/internal/user/service"
	"lefit/backend/internal/workout"
)

func fixtureSite() config.SiteConfig {
	return config.SiteConfig{Operator: "测试站点", Email: "test@example.invalid", ICP: "测ICP备00000000号-1", SecurityNumber: "测公网安备 00000000000000 号", SecurityURL: "https://beian.mps.gov.cn/#/query/webSearch?code=00000000000000", SecurityIcon: "/record.png"}
}

func TestPublicAllowlist(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	cfg := fixtureSite()
	require.NotNil(t, siteData(cfg, log).Security)
	for _, bad := range []string{"", "javascript:alert(1)", "https://beian.mps.gov.cn@invalid.example/", "https://beian.mps.gov.cn.evil.invalid/", cfg.SecurityURL + "&redirect=x", cfg.SecurityURL + "1"} {
		c := cfg
		c.SecurityURL = bad
		require.Nil(t, siteData(c, log).Security)
	}
	cfg.SecurityIcon = "//example.invalid/icon"
	require.Nil(t, siteData(cfg, log).Security)
	require.Nil(t, siteData(config.SiteConfig{}, log).Security)
	for _, k := range []string{"OPERATOR", "EMAIL", "ICP"} {
		require.Contains(t, buf.String(), "LEFIT_SITE_"+k)
	}
	cfg.Operator = "<script>alert(1)</script>"
	cfg.Email = "a@example.invalid?bcc=bad"
	cfg.ICP = "<i>"
	result := siteData(cfg, log)
	require.Empty(t, result.Operator+result.Email+result.ICP)
	require.NotContains(t, buf.String(), "script")
}

func TestTermsMySQL(t *testing.T) {
	dsn := os.Getenv("LEFIT_PHASE20_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated migrated MySQL")
	}
	require.Regexp(t, regexp.MustCompile(`@tcp\(127\.0\.0\.1:[0-9]+\)/lefit_phase20_test\?`), dsn)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	users := userrepo.New(db)
	tokens := token.NewManager(strings.Repeat("x", 32), time.Hour)
	h := handler.New(service.New(users, refreshrepo.New(db), tokens, time.Hour, bcrypt.MinCost, log), time.Hour, false, "")
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.ErrorHandler(log))
	RegisterPublicSite(r, fixtureSite(), log)
	RegisterRoutes(r, h)
	group := r.Group("/api/v1", middleware.Auth(tokens, users))
	group.GET("/users/me", userhandler.New().Me)
	RegisterConfirmations(group, db)
	privacy.Register(group, db, nil)
	memory.New(db, nil).Register(group)
	workout.Register(group, workout.New(db, nil, nil))
	pose.RegisterRoutes(group, posehandler.New(poseservice.New(poserepo.New(db), log)))
	group.GET("/probe", middleware.RequireRole("USER"), func(c *gin.Context) { c.Status(204) })
	call := func(method, path, access string, body any, want int) map[string]any {
		t.Helper()
		wire, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(wire))
		if access != "" {
			req.Header.Set("Authorization", "Bearer "+access)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, want, rec.Code, path)
		require.NotEmpty(t, rec.Header().Get("X-Request-ID"))
		var result map[string]any
		if want != 204 {
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
		}
		return result
	}
	site := call("GET", "/public/site", "", nil, 200)["data"].(map[string]any)
	require.Len(t, site, 5)
	name := fmt.Sprintf("p%d", time.Now().UnixNano())
	const password = "test-account-only"
	request := gin.H{"username": name, "email": name + "@example.invalid", "password": password, "role": "ADMIN"}
	register := func(want int) map[string]any { return call("POST", "/auth/register", "", request, want) }
	require.Equal(t, 1014., register(400)["code"])
	for k := range terms.Current() {
		v := terms.Current()
		delete(v, k)
		request["confirmations"] = v
		require.Equal(t, 1014., register(400)["code"])
		v[k] = "old"
		require.Equal(t, 1015., register(409)["code"])
	}
	request["confirmations"] = terms.Current()
	// Inject a failure at the last insert without changing any database schema.
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("terms:fail", func(tx *gorm.DB) {
		if tx.Statement.Table == "user_confirmations" {
			tx.AddError(fmt.Errorf("injected failure"))
		}
	}))
	register(500)
	require.NoError(t, db.Callback().Create().Remove("terms:fail"))
	var count int64
	require.NoError(t, db.Table("users").Where("username=?", name).Count(&count).Error)
	require.Zero(t, count)
	a := register(200)["data"].(map[string]any)["user"].(map[string]any)
	require.Equal(t, "USER", a["role"])
	register(409)
	aid := uint64(a["id"].(float64))
	require.NoError(t, db.Table("user_confirmations").Where("user_id=? AND confirmed_at IS NOT NULL", aid).Count(&count).Error)
	require.EqualValues(t, 3, count)
	require.NoError(t, db.Table("user_roles").Where("user_id=? AND role_id=1", aid).Count(&count).Error)
	require.EqualValues(t, 1, count)
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	seed := func(suffix, role string) *model.User {
		u := &model.User{Username: name + suffix, Email: name + suffix + "@example.invalid", PasswordHash: string(hash), Status: model.StatusActive}
		require.NoError(t, users.CreateWithRole(context.Background(), u, role))
		return u
	}
	b, admin := seed("b", "USER"), seed("admin", "ADMIN")
	login := func(username string) map[string]any {
		return call("POST", "/auth/login", "", gin.H{"usernameOrEmail": username, "password": password}, 200)["data"].(map[string]any)
	}
	data := login(b.Username)
	require.Len(t, data["user"].(map[string]any)["pending_confirmations"], 3)
	bt := data["access_token"].(string)
	at := login(name)["access_token"].(string)
	adminToken := login(admin.Username)["access_token"].(string)
	const confirm = "/users/me/confirmations"
	call("GET", "/probe", bt, nil, 409)
	call("GET", "/users/me", bt, nil, 200)
	memories := call("GET", "/memories", bt, nil, 200)["data"].(map[string]any)
	call("POST", "/memories", bt, gin.H{"action": "enable", "consent": memories["consent"]}, 403)
	call("POST", "/memories", bt, gin.H{"action": "clear", "consent": memories["consent"]}, 403)
	call("GET", "/probe", at, nil, 204)
	call("POST", confirm, "", request, 401)
	call("POST", confirm, adminToken, request, 403)
	call("POST", confirm, at, gin.H{"user_id": b.ID, "confirmations": terms.Current()}, 200)
	pending, err := users.Pending(context.Background(), b.ID)
	require.NoError(t, err)
	require.Len(t, pending, 3)
	call("POST", confirm, bt, gin.H{}, 400)
	call("POST", confirm, bt, request, 200)
	call("POST", confirm, bt, request, 200)
	call("GET", "/probe", bt, nil, 204)
	require.NoError(t, db.Table("user_confirmations").Where("user_id=? AND kind='privacy'", b.ID).Update("version", "previous").Error)
	pending, err = users.Pending(context.Background(), b.ID)
	require.NoError(t, err)
	require.Equal(t, terms.Versions{"privacy": terms.Current()["privacy"]}, pending)
	call("GET", "/probe", bt, nil, 409)
	call("POST", confirm, bt, gin.H{"confirmations": terms.Versions{"privacy": "previous"}}, 409)
	call("POST", confirm, bt, gin.H{"confirmations": pending}, 200)
	require.NoError(t, db.Table("user_confirmations").Where("user_id=?", b.ID).Count(&count).Error)
	require.EqualValues(t, 4, count)
	_, err = userservice.NewAdmin(userrepo.NewAdmin(db), log).UpdateStatus(context.Background(), admin.ID, b.ID, "disabled")
	require.NoError(t, err)
	call("GET", "/probe", bt, nil, 403)
	call("POST", confirm, bt, request, 403)
	call("GET", "/probe", at, nil, 204)
	t.Log("rollback=0, A=1 role/3 confirmations, B=0 -> 3 -> 4, disabled=403, admin=403")
	if os.Getenv("LEFIT_TERMS_BROWSER") == "1" {
		old := seed("old", "USER")
		changed := seed("changed", "USER")
		require.NoError(t, terms.Save(db, changed.ID, terms.Versions{"terms": terms.Current()["terms"], "privacy": "previous", "adult": terms.Current()["adult"]}))
		srv := httptest.NewServer(r)
		defer srv.Close()
		cmd := exec.Command("node", "scripts/terms-desktop.cjs", srv.URL, name)
		cmd.Dir = "../../../frontend"
		out, err := cmd.CombinedOutput()
		t.Log(string(out))
		require.NoError(t, err)
		for _, u := range []*model.User{old, changed} {
			pending, err = users.Pending(context.Background(), u.ID)
			require.NoError(t, err)
			require.Empty(t, pending)
		}
	}
}
