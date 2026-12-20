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
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/platform/config"
	"lefit/backend/internal/platform/ratelimit"
	redisclient "lefit/backend/internal/platform/redis"
	"lefit/backend/internal/terms"
	userhandler "lefit/backend/internal/user/handler"
	"lefit/backend/internal/user/model"
	userrepo "lefit/backend/internal/user/repository"
	"net/http"
)

func TestAbuseMySQL(t *testing.T) {
	dsn, url := os.Getenv("LEFIT_PHASE21_TEST_DSN"), os.Getenv("LEFIT_REDIS_URL")
	if dsn == "" || url == "" {
		t.Skip("isolated MySQL and Redis required")
	}
	require.Regexp(t, regexp.MustCompile(`@tcp\(127\.0\.0\.1:[0-9]+\)/lefit_phase21_test\?`), dsn)
	require.Regexp(t, `^redis://127\.0\.0\.1:\d+/\d+$`, url)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	pool, _ := db.DB()
	defer pool.Close()
	ctx := context.Background()
	client, err := redisclient.New(ctx, redisclient.Options{URL: url})
	require.NoError(t, err)
	defer client.Close()
	now := time.Now()
	name := fmt.Sprintf("p%d", now.UnixNano())
	users := userrepo.New(db)
	tokens := token.NewManager(strings.Repeat("x", 32), time.Hour)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := service.New(users, refreshrepo.New(db), tokens, time.Hour, bcrypt.MinCost, log)
	cfg := config.RateLimitConfig{LoginAttempts: 2, LoginIPAttempts: 20, LoginWindow: time.Second, LoginLock: time.Second, RegisterAttempts: 3, RegisterWindow: time.Minute, RegisterGlobalPerMinute: 200, LoginGlobalPerMinute: 200, HashConcurrency: 2, HashPerMinute: 200}
	setup := func(web bool) *gin.Engine {
		limits := ratelimit.New(client)
		if web {
			cfg.RegisterAttempts = 1
			cfg.RegisterWindow = 5 * time.Second
			cfg.LoginAttempts = 1
			cfg.LoginWindow = 3 * time.Second
			cfg.LoginLock = 3 * time.Second
		} else {
			limits = limits.WithClock(func() time.Time { return now })
		}
		h := handler.New(svc, time.Hour, !web, "").WithProtection(limits, cfg, name+fmt.Sprint(web))
		gin.SetMode(gin.TestMode)
		r := gin.New()
		r.RemoteIPHeaders = []string{"X-Real-IP"}
		require.NoError(t, r.SetTrustedProxies([]string{"172.28.0.10"}))
		r.Use(middleware.RequestID(), middleware.ErrorHandler(log), middleware.CSRFProtection([]string{"https://test.invalid", "http://127.0.0.1:34942"}))
		RegisterPublicSite(r, fixtureSite(), log)
		RegisterRoutes(r, h, RouteLimits{Register: h.Source("register"), Login: h.Source("login"), Refresh: h.Source("refresh")})
		group := r.Group("/api/v1", middleware.Auth(tokens, users))
		group.GET("/users/me", userhandler.New().Me)
		RegisterConfirmations(group, db)
		privacy.Register(group, db, nil)
		group.GET("/admin/ping", middleware.RequireRole("ADMIN"), h.AdminPing)
		return r
	}
	r := setup(false)
	const pass = "synthetic-only-21"
	const ip = "192.0.2.1"
	const other = "[2001:db8::7]"
	origin := "https://test.invalid"
	fakeIP := "198.51.100.4"
	call := func(path, addr string, body any, cookie *http.Cookie, bearer string, want int) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(body)
		if data, ok := body.([]byte); ok {
			raw = data
		}
		method := "POST"
		if bearer != "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, "/api/v1/"+path, bytes.NewReader(raw))
		req.RemoteAddr = addr + ":1234"
		req.Header.Set("Origin", origin)
		req.Header.Set("X-Real-IP", fakeIP)
		req.Header.Set("X-Forwarded-For", fakeIP)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		require.Equal(t, want, rec.Code, path)
		require.NotEmpty(t, rec.Header().Get("X-Request-ID"))
		if want == 429 {
			require.NotEmpty(t, rec.Header().Get("Retry-After"))
		}
		return rec
	}
	reg := func(addr, suffix string, want int) *httptest.ResponseRecorder {
		return call("auth/register", addr, gin.H{"username": name + suffix, "email": name + suffix + "@example.invalid", "password": pass, "confirmations": terms.Current()}, nil, "", want)
	}
	held, err := ratelimit.New(client).Acquire(ctx, ratelimit.Bucket{Key: "hash:active", Limit: 1, TTL: time.Minute, Lease: true})
	require.NoError(t, err)
	require.Empty(t, held.Blocked)
	held2, err := ratelimit.New(client).Acquire(ctx, ratelimit.Bucket{Key: "hash:active", Limit: 2, TTL: time.Minute, Lease: true})
	require.NoError(t, err)
	require.Empty(t, held2.Blocked)
	reg("192.0.2.9", "busy", 429)
	held.Release()
	held2.Release()
	reg(ip, "a", 200)
	require.Contains(t, reg(ip, "a", 409).Body.String(), "AUTH_REGISTRATION_CONFLICT")
	reg(ip, "b", 200)
	fakeIP = "203.0.113.8"
	require.Equal(t, "60", reg(ip, "c", 429).Header().Get("Retry-After"))
	reg(other, "d", 200)
	now = now.Add(59 * time.Second)
	require.Equal(t, "1", reg(ip, "c", 429).Header().Get("Retry-After"))
	now = now.Add(time.Second)
	reg(ip, "c", 200)
	fakeIP = ip
	reg("172.28.0.10", "a", 409)
	reg(ip, "a", 409)
	reg("172.28.0.10", "e", 429)
	call("auth/register", other, bytes.Repeat([]byte("x"), 8193), nil, "", 413)
	call("auth/register", other, []byte{0xff}, nil, "", 400)
	call("auth/register", other, gin.H{"username": name, "email": name + "@example.invalid", "password": strings.Repeat("文", 25), "confirmations": terms.Current()}, nil, "", 400)
	var rows int64
	count := func(query string, args ...any) int64 {
		require.NoError(t, db.Raw(query, args...).Scan(&rows).Error)
		return rows
	}
	require.EqualValues(t, 4, count("SELECT COUNT(*) FROM users WHERE username LIKE ?", name+"%"))
	require.EqualValues(t, 12, count("SELECT COUNT(*) FROM user_confirmations c JOIN users u ON u.id=c.user_id WHERE username LIKE ?", name+"%"))
	hash, _ := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.MinCost)
	admin := &model.User{Username: name + "admin", Email: name + "admin@example.invalid", PasswordHash: string(hash), Status: model.StatusActive}
	require.NoError(t, users.CreateWithRole(ctx, admin, "ADMIN"))
	login := func(addr, id, pw string, want int) *httptest.ResponseRecorder {
		return call("auth/login", addr, gin.H{"usernameOrEmail": id, "password": pw}, nil, "", want)
	}
	login(ip, name+"a", "bad", 401)
	login(ip, " "+strings.ToUpper(name+"a")+" ", "bad", 401)
	login(ip, name+"a", pass, 429)
	login(ip, name+"unknown", pass, 401)
	login(ip, name+"b", pass, 200)
	a := login(other, name+"a", pass, 200)
	cookie := a.Result().Cookies()[0]
	require.True(t, cookie.Secure && cookie.HttpOnly && cookie.SameSite == http.SameSiteLaxMode && cookie.Path == "/api/v1/auth")
	tokenOf := func(rec *httptest.ResponseRecorder) string {
		var result struct {
			Data struct {
				Token string `json:"access_token"`
			}
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
		return result.Data.Token
	}
	call("admin/ping", ip, nil, nil, tokenOf(a), 403)
	call("admin/ping", ip, nil, nil, tokenOf(login(ip, admin.Username, pass, 200)), 200)
	origin = ""
	call("auth/refresh", ip, nil, cookie, "", 403)
	origin = "https://untrusted.invalid"
	call("auth/refresh", ip, nil, cookie, "", 403)
	origin = "https://test.invalid"
	next := call("auth/refresh", ip, nil, cookie, "", 200).Result().Cookies()[0]
	require.False(t, cookie.Value == next.Value)
	call("auth/refresh", ip, nil, cookie, "", 401)
	call("auth/refresh", ip, nil, next, "", 401)
	require.Zero(t, count("SELECT COUNT(*) FROM refresh_tokens t JOIN users u ON u.id=t.user_id WHERE username=? AND revoked_at IS NULL", name+"a"))
	now = now.Add(time.Minute)
	time.Sleep(1100 * time.Millisecond)
	login(ip, name+"a", pass, 200)
	t.Log("users=4 confirmations=12, USER=403 ADMIN=200 replay=401 active=0 recovered=200")
	if os.Getenv("LEFIT_ABUSE_BROWSER") == "1" {
		srv := httptest.NewServer(setup(true))
		defer srv.Close()
		cmd := exec.Command("node", "scripts/abuse-desktop.cjs", srv.URL, name)
		cmd.Dir = "../../../frontend"
		out, err := cmd.CombinedOutput()
		t.Log(string(out))
		require.NoError(t, err)
		require.EqualValues(t, 2, count("SELECT COUNT(*) FROM users WHERE username IN (?,?)", name+"web0", name+"web1"))
	}
	require.NoError(t, client.Close())
	reg(ip, "offline", 503)
}
