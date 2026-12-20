package equipment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	audit "lefit/backend/internal/audit/repository"
	"lefit/backend/internal/equipment/handler"
	"lefit/backend/internal/equipment/model"
	"lefit/backend/internal/equipment/repository"
	"lefit/backend/internal/equipment/service"
	files "lefit/backend/internal/file/repository"
	"lefit/backend/internal/middleware"
	planmodel "lefit/backend/internal/plan/model"
	planrepo "lefit/backend/internal/plan/repository"
	plansvc "lefit/backend/internal/plan/service"
	"lefit/backend/internal/platform/cache"
	"lefit/backend/internal/platform/database"
	redisclient "lefit/backend/internal/platform/redis"
)

func fixture(t *testing.T) (*gin.Engine, *gorm.DB, uint64) {
	t.Helper()
	ctx := context.Background()
	dsn := os.Getenv("LEFIT_PHASE12_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated lefit_phase12_test")
	}
	cfg, err := mysql.ParseDSN(dsn)
	require.NoError(t, err)
	require.Equal(t, "lefit_phase12_test", cfg.DBName)
	db, err := database.Open(ctx, database.Options{DSN: dsn, MaxOpenConns: 5, MaxIdleConns: 2})
	require.NoError(t, err)
	pool, _ := db.DB()
	t.Cleanup(func() { pool.Close() })
	name := uuid.NewString()
	require.NoError(t, db.Exec("INSERT INTO users(username,email,password_hash) VALUES(?,?,?)", name, name+"@example.invalid", "!").Error)
	var uid uint64
	require.NoError(t, db.Raw("SELECT id FROM users WHERE username=?", name).Scan(&uid).Error)
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.ErrorHandler(slog.Default()), func(c *gin.Context) {
		c.Set(middleware.ContextUserIDKey, uid)
		role := "USER"
		if c.GetHeader("Authorization") == "Bearer fixture-admin" {
			role = "ADMIN"
		}
		c.Set(middleware.ContextUserRoleKey, role)
	})
	svc := service.New(repository.New(db), files.New(db), nil, nil)
	if addr := os.Getenv("LEFIT_REDIS_URL"); addr != "" {
		client, err := redisclient.New(ctx, redisclient.Options{URL: addr})
		require.NoError(t, err)
		t.Cleanup(func() { client.Close() })
		svc.WithCache(cache.New(client), time.Minute, time.Minute, time.Minute)
	}
	h := handler.New(svc)
	api := r.Group("/api/v1")
	RegisterUserRoutes(api, h)
	RegisterAdminRoutes(api.Group("/admin", middleware.RequireRole("ADMIN"), middleware.AdminAudit(audit.New(db), nil)), h)
	RegisterInternalRoutes(r.Group("", middleware.InternalAuth("fixture")), NewInternal(svc))
	return r, db, uid
}

func TestCatalogMySQL(t *testing.T) {
	r, db, uid := fixture(t)
	call := func(role, method, path string, body any, status int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		if role == "admin" {
			req.Header.Set("Authorization", "Bearer fixture-admin")
		}
		if role == "internal" {
			req.Header.Set("X-Internal-Key", "fixture")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, "%s %s", path, w.Body.String())
		var env struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
		return env.Data
	}
	admin := "/api/v1/admin/"
	public := "/api/v1/"
	internal := "/internal/v1/equipment/published"
	call("user", "POST", admin+"exercises", nil, 403)
	call("user", "POST", admin+"equipment", nil, 403)
	call("user", "GET", internal, nil, 403)
	name := uuid.NewString()[:8]
	category := call("admin", "POST", admin+"equipment-categories", gin.H{"name": name}, 200)["category"].(map[string]any)["id"].(float64)
	create := func(label, status string, free bool) (string, gin.H) {
		payload := gin.H{"name": label + name, "aliases": []string{label + "别名" + name}, "primary_muscles": []string{"chest"}, "secondary_muscles": []string{"triceps"}, "bodyweight": free, "pattern": name, "source": "test", "steps": "test", "status": status}
		id := call("admin", "POST", admin+"exercises", payload, 200)["exercise"].(map[string]any)["id"]
		return fmt.Sprint(id), payload
	}
	a, fields := create("甲", "published", false)
	b, _ := create("乙", "published", false)
	c, _ := create("丙", "draft", true)
	create("丁", "published", true)
	fields["secondary_muscles"] = []string{"chest"}
	call("admin", "PUT", admin+"exercises/"+a, fields, 400)
	fields["secondary_muscles"] = []string{"triceps"}
	var ids []uint64
	require.NoError(t, json.Unmarshal([]byte("["+a+","+b+","+c+"]"), &ids))
	image := func(purpose string) uint64 {
		key := uuid.NewString()
		require.NoError(t, db.Exec("INSERT INTO files(owner_user_id,object_key,original_name,mime_type,size_bytes,kind,purpose) VALUES(?,?,'x.jpg','image/jpeg',100,'image',?)", uid, key, purpose).Error)
		var id uint64
		require.NoError(t, db.Raw("SELECT id FROM files WHERE object_key=?", key).Scan(&id).Error)
		return id
	}
	step := image("equipment_image")
	reqInvalid := gin.H{"name": "失效关联", "summary": "简介", "category_id": category, "exercise_ids": []uint64{0}}
	call("admin", "POST", admin+"equipment", reqInvalid, 400)
	reqInvalid["exercise_ids"] = []uint64{999999999}
	call("admin", "POST", admin+"equipment", reqInvalid, 400)
	call("user", "GET", public+"equipment?muscle=unknown", nil, 400)
	guide := gin.H{"aliases": []string{"设备" + name}, "step_images": []uint64{image("food_image")}}
	req := gin.H{"name": "机器" + name, "summary": "简介", "usage_steps": []string{"第一步"}, "category_id": category, "exercise_ids": ids, "guide": guide}
	call("admin", "POST", admin+"equipment", req, 404)
	guide["step_images"] = []uint64{step}
	var machines []string
	for i := 0; i < 3; i++ {
		id := fmt.Sprint(call("admin", "POST", admin+"equipment", req, 200)["equipment"].(map[string]any)["id"])
		if i < 2 {
			call("admin", "PUT", admin+"equipment/"+id+"/status", gin.H{"status": "published"}, 200)
		}
		machines = append(machines, id)
	}
	if os.Getenv("LEFIT_CATALOG_DESKTOP") == "1" {
		server := httptest.NewServer(r)
		defer server.Close()
		cmd := exec.Command("node", "scripts/catalog-desktop.cjs", server.URL, name, machines[2])
		cmd.Dir = "../../../frontend"
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		require.NoError(t, cmd.Run())
	}
	ctx := context.Background()
	repo := repository.New(db)
	allowed, err := repo.IsFileInPublishedEquipment(ctx, step)
	require.NoError(t, err)
	require.True(t, allowed)
	used, err := files.New(db).IsReferenced(ctx, step)
	require.NoError(t, err)
	require.True(t, used)
	filters := fmt.Sprintf("?category_id=%.0f&muscle=chest&query=%s", category, url.QueryEscape("甲别名"+name))
	list := public + "equipment" + filters + "&size=1"
	first := call("user", "GET", list, nil, 200)
	require.EqualValues(t, 2, first["total"])
	require.Equal(t, first, call("user", "GET", list, nil, 200))
	second := call("user", "GET", list+"&page=2", nil, 200)
	require.NotEqual(t, first["items"], second["items"])
	ai := call("internal", "GET", internal+filters+"&limit=1", nil, 200)
	require.Equal(t, first["total"], ai["total"])
	item := ai["items"].([]any)[0].(map[string]any)
	require.Equal(t, first["items"].([]any)[0].(map[string]any)["id"], item["id"])
	require.Len(t, item["exercises"], 2)
	require.EqualValues(t, 0, call("user", "GET", public+"equipment?muscle=back&category_id="+fmt.Sprint(category), nil, 200)["total"])
	require.NotContains(t, fmt.Sprint(ai), "丙"+name)
	for term, n := range map[string]int{"设备" + name: 2, "胸大肌": 2, "丙别名" + name: 0, "%": 0} {
		path := fmt.Sprintf("%sequipment?category_id=%.0f&query=%s", public, category, url.QueryEscape(term))
		require.EqualValues(t, n, call("user", "GET", path, nil, 200)["total"], term)
	}
	actions := "/internal/v1/exercises/published?query=" + url.QueryEscape("怎么做丁别名"+name)
	require.EqualValues(t, 1, call("internal", "GET", actions, nil, 200)["total"])
	require.EqualValues(t, 0, call("internal", "GET", "/internal/v1/exercises/published?query="+url.QueryEscape("丙"+name), nil, 200)["total"])
	detail := public + "equipment/" + machines[1]
	call("user", "GET", detail, nil, 200)
	call("user", "GET", public+"equipment/"+machines[2], nil, 404)
	alt := public + "exercises/" + a + "/alternatives"
	require.Len(t, call("user", "POST", alt, gin.H{}, 200)["items"], 1)
	require.Len(t, call("user", "POST", alt, gin.H{"equipment_ids": []json.Number{json.Number(machines[0])}}, 200)["items"], 2)
	require.Empty(t, call("user", "POST", alt, gin.H{"muscle": "core"}, 200)["items"])
	require.NotEmpty(t, call("user", "POST", alt, gin.H{"avoid_muscles": []string{"triceps"}}, 200)["reason"])
	call("user", "POST", alt, gin.H{"unknown": 1}, 400)
	call("user", "POST", alt, nil, 400)
	plans := planrepo.New(db)
	legacy := &planmodel.Plan{UserID: uid, AssistantMessageID: uuid.NewString(), Status: "adopted", PlanJSON: fmt.Sprintf(`{"days":[{"exercises":[{"name":"甲别名%s"},{"name":"未匹配"}]}]}`, name)}
	require.NoError(t, plans.Create(ctx, legacy))
	history := plansvc.New(plans, nil, nil).WithCatalog(repo)
	before, err := history.Get(ctx, uid, legacy.ID)
	require.NoError(t, err)
	require.Contains(t, string(before.PlanJSON), `"exercise_id":`+a)
	_, err = history.Get(ctx, uid+1, legacy.ID)
	require.Error(t, err)
	rev, err := repo.Revision(ctx)
	require.NoError(t, err)
	call("admin", "PUT", admin+"equipment/"+machines[1]+"/status", gin.H{"status": "draft"}, 200)
	now, err := repo.Revision(ctx)
	require.NoError(t, err)
	require.NotEqual(t, rev, now)
	call("user", "GET", detail, nil, 404)
	call("internal", "GET", internal+"/"+machines[1], nil, 404)
	require.EqualValues(t, 1, call("user", "GET", list, nil, 200)["total"])
	fields["status"] = "draft"
	call("admin", "PUT", admin+"exercises/"+a, fields, 200)
	require.EqualValues(t, 0, call("user", "GET", list, nil, 200)["total"])
	require.EqualValues(t, 0, call("internal", "GET", internal+filters, nil, 200)["total"])
	require.NotEmpty(t, call("user", "POST", alt, gin.H{}, 200)["reason"])
	after, err := history.Get(ctx, uid, legacy.ID)
	require.NoError(t, err)
	require.Contains(t, string(after.PlanJSON), "甲别名"+name)
	require.Contains(t, string(after.PlanJSON), "未匹配")
	require.NotContains(t, string(after.PlanJSON), "exercise_id")
	stored, err := plans.FindByID(ctx, uid, legacy.ID)
	require.NoError(t, err)
	require.JSONEq(t, legacy.PlanJSON, stored.PlanJSON)
	req["save_as_draft"] = true
	call("admin", "PUT", admin+"equipment/"+machines[0], req, 200)
	allowed, err = repo.IsFileInPublishedEquipment(ctx, step)
	require.NoError(t, err)
	require.False(t, allowed)
	var logged int64
	require.NoError(t, db.Raw("SELECT COUNT(*) FROM admin_audit_logs WHERE actor_user_id=? AND action='exercise.update' AND result='success'", uid).Scan(&logged).Error)
	require.EqualValues(t, 1, logged)
}

func TestVocabulary(t *testing.T) {
	require.Equal(t, []string{"chest"}, model.MuscleCodes(" 胸大肌 "))
	require.Len(t, model.MuscleCodes("腿部"), 3)
	require.Empty(t, model.MuscleCodes("未知"))
}
