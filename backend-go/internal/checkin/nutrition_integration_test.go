package checkin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"lefit/backend/internal/file"
	fh "lefit/backend/internal/file/handler"
	"lefit/backend/internal/journal"
	"lefit/backend/internal/privacy"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/checkin"
	"lefit/backend/internal/checkin/handler"
	"lefit/backend/internal/checkin/repository"
	"lefit/backend/internal/checkin/service"
	"lefit/backend/internal/common/apperr"
	fileRepo "lefit/backend/internal/file/repository"
	files "lefit/backend/internal/file/service"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/platform/database"
)

type sampleVision struct{}

func (sampleVision) RecognizeFood(_ context.Context, r ai.VisionRecognitionRequest) (*ai.VisionRecognitionResult, error) {
	if r.Question == "失败" {
		return nil, apperr.ErrAIVisionFailed
	}
	if r.Question != "米饭" {
		question := "这是哪种食物？"
		return &ai.VisionRecognitionResult{NeedsClarification: true, ClarificationQuestion: &question}, nil
	}
	amount, unit, low, high := 100.0, "g", 120, 140
	return &ai.VisionRecognitionResult{Items: []ai.VisionItem{{ItemKey: "0", Name: "米饭", Category: "food", PortionValue: &amount, PortionUnit: &unit, CaloriesMin: &low, CaloriesMax: &high, Basis: "按熟饭估算", SourceType: "model_estimate"}}}, nil
}

func fixture(t *testing.T, vision service.AIClient) (*gin.Engine, *service.Service, uint64, uint64, uint64) {
	t.Helper()
	dsn := os.Getenv("LEFIT_PHASE10_TEST_DSN")
	if dsn == "" {
		t.Skip("set LEFIT_PHASE10_TEST_DSN for an isolated lefit_phase10_test schema")
	}
	cfg, err := mysql.ParseDSN(dsn)
	require.NoError(t, err)
	require.Equal(t, "lefit_phase10_test", cfg.DBName)
	ctx := context.Background()
	db, err := database.Open(ctx, database.Options{DSN: dsn, MaxOpenConns: 12, MaxIdleConns: 2})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { pool.Close() })
	username := uuid.NewString()
	require.NoError(t, db.Exec("INSERT INTO users(username,email,password_hash) VALUES(?,?,?)", username, username+"@example.invalid", "!").Error)
	var uid, fid uint64
	require.NoError(t, db.Raw("SELECT id FROM users WHERE username=?", username).Scan(&uid).Error)
	require.NoError(t, db.Exec("INSERT INTO files(owner_user_id,object_key,original_name,mime_type,size_bytes,kind,purpose) VALUES(?,?,'test.jpg','image/jpeg',100,'image','food_image')", uid, username).Error)
	require.NoError(t, db.Raw("SELECT id FROM files WHERE owner_user_id=?", uid).Scan(&fid).Error)
	require.NoError(t, db.Exec("INSERT INTO files(owner_user_id,object_key,original_name,mime_type,size_bytes,kind,purpose,variant,parent_file_id,sticker_style,style_version) VALUES(?,?,'test.png','image/png',100,'image','food_sticker','sticker',?,'pixel',?)", uid, username+"-sticker", fid, files.DefaultStickerStyleVersionPixel).Error)
	fileService := files.New(fileRepo.New(db), nil, nil, nil, files.Options{}, nil)
	svc := service.New(repository.New(db), vision, fileService, nil, service.Options{TokenSecret: uuid.NewString()}, nil)
	router := gin.New()
	router.Use(middleware.RequestID(), middleware.ErrorHandler(slog.Default()), func(c *gin.Context) {
		if c.GetHeader("Authorization") == "Bearer fixture" {
			c.Set(middleware.ContextUserIDKey, uid)
			c.Set(middleware.ContextUserRoleKey, "USER")
		}
		if c.GetHeader("Authorization") == "Bearer other" {
			c.Set(middleware.ContextUserIDKey, uid+1)
		}
	})
	group := router.Group("/api/v1")
	if t.Name() == "TestJournalDesktop" {
		privacy.Register(group, db, nil)
	}
	checkin.RegisterRoutes(group, handler.New(svc))
	journal.Register(group, db, nil)
	file.RegisterStickerRoutes(group, fh.New(fileService))
	var life uint64
	require.NoError(t, db.Exec("INSERT INTO files(owner_user_id,object_key,original_name,mime_type,size_bytes,kind,purpose) VALUES(?,?,'life.jpg','image/jpeg',100,'image','food_image')", uid, username+"-life").Error)
	require.NoError(t, db.Raw("SELECT id FROM files WHERE object_key=?", username+"-life").Scan(&life).Error)
	require.NoError(t, db.Exec("INSERT INTO files(owner_user_id,object_key,original_name,mime_type,size_bytes,kind,purpose,variant,parent_file_id,sticker_style,style_version) VALUES(?,?,'life.png','image/png',100,'image','food_sticker','sticker',?,'pixel',?)", uid, username+"-life-sticker", life, files.DefaultStickerStyleVersionPixel).Error)
	return router, svc, uid, fid, life
}

func TestNutritionHTTPMySQL(t *testing.T) {
	router, svc, uid, fid, _ := fixture(t, sampleVision{})
	type obj = map[string]any
	send := func(method, path, user string, data obj) (int, obj) {
		raw, _ := json.Marshal(data)
		req := httptest.NewRequest(method, "/api/v1/food/"+path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+user)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		var result struct {
			Data obj `json:"data"`
		}
		json.Unmarshal(resp.Body.Bytes(), &result)
		return resp.Code, result.Data
	}
	call := func(method, path, user string, data obj, want int) obj {
		t.Helper()
		code, body := send(method, path, user, data)
		require.Equal(t, want, code, path)
		return body
	}
	post := func(path string, data obj, want int) obj {
		t.Helper()
		return call("POST", path, "fixture", data, want)
	}
	call("POST", "recognitions", "other", obj{"file_id": fid}, 404)
	call("POST", "recognitions", "", obj{"file_id": fid}, 401)
	post("recognitions", obj{"file_id": fid, "question": "失败"}, 502)
	first := post("recognitions", obj{"file_id": fid}, 200)
	require.Equal(t, true, first["needs_clarification"])
	rec := post("recognitions", obj{"file_id": fid, "question": "米饭"}, 200)
	item := obj{"item_key": "0", "name": "米饭", "category": "food", "portion_value": 150, "portion_unit": "g", "scale": 1}
	r := obj{"recognition_token": rec["recognition_token"], "items": []obj{item}, "revision": 3}
	preview := post("recognitions/recalculate", r, 200)
	require.Equal(t, 180.0, preview["total_calories_min"])
	require.Equal(t, 210.0, preview["total_calories_max"])
	r["revision"] = 2
	post("recognitions/recalculate", r, 410)
	now := time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600)).Truncate(time.Second)
	payload := obj{"request_id": uuid.NewString(), "meal": "lunch", "occurred_at": now, "items": []obj{item}}
	post("checkins", payload, 400)
	payload["reviewed"] = true
	payload["recognition_token"] = rec["recognition_token"]
	item["portion_value"] = 100
	post("checkins", payload, 410)
	payload["recognition_token"] = preview["recognition_token"]
	post("checkins", payload, 400)
	item["portion_value"] = 150
	delete(payload, "reviewed")
	post("checkins", payload, 400)
	payload["reviewed"] = true
	var wg sync.WaitGroup
	ids := make(chan float64, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, body := send("POST", "checkins", "fixture", payload)
			if code != 200 {
				t.Errorf("retry returned %d", code)
				return
			}
			ids <- body["checkin"].(obj)["id"].(float64)
		}()
	}
	wg.Wait()
	close(ids)
	id := <-ids
	require.Positive(t, id)
	for got := range ids {
		require.Equal(t, id, got)
	}
	payload["request_id"] = uuid.NewString()
	post("checkins", payload, 410)
	path := fmt.Sprintf("checkins/%.0f", id)
	row := call("GET", path, "fixture", nil, 200)["checkin"].(obj)
	require.Equal(t, 180.0, row["total_calories_min"])
	require.Equal(t, 210.0, row["total_calories_max"])
	saved := row["items"].([]any)[0].(obj)
	require.NotNil(t, saved["sticker_file_id"])
	yesterday := now.AddDate(0, 0, -1)
	change := obj{"request_id": uuid.NewString(), "meal": "dinner", "occurred_at": yesterday, "items": []obj{saved}}
	call("PUT", path, "other", change, 404)
	call("DELETE", path, "other", nil, 404)
	call("GET", path, "other", nil, 404)
	changed := call("PUT", path, "fixture", change, 200)["checkin"].(obj)
	require.Equal(t, saved["sticker_file_id"], changed["items"].([]any)[0].(obj)["sticker_file_id"])
	summary := func(day time.Time) obj {
		return call("GET", "summary?date="+day.Format(time.DateOnly), "fixture", nil, 200)
	}
	require.Equal(t, "empty", summary(now)["nutrition_status"])
	require.Equal(t, 210.0, summary(yesterday)["total_calories_max"])
	stats := svc.CheckinStats(context.Background(), uid, 7)
	require.Equal(t, 210, *stats.AvgCaloriesMax)
	require.Equal(t, 1, stats.CheckinDays)
	call("DELETE", path, "fixture", nil, 200)
	require.False(t, svc.CheckinStats(context.Background(), uid, 7).Available)
	require.Equal(t, "empty", summary(yesterday)["nutrition_status"])
	manual := obj{"name": "水", "category": "food", "portion_value": 1, "portion_unit": "杯", "calories_min": 0, "calories_max": 0}
	change["items"] = []obj{manual}
	created := post("checkins/manual", change, 200)["checkin"].(obj)
	require.Nil(t, created["original_file_id"])
	require.Nil(t, created["protein_g_min"])
	require.Equal(t, created["id"], post("checkins/manual", change, 200)["checkin"].(obj)["id"])
	require.Equal(t, "partial", summary(yesterday)["nutrition_status"])
	require.Equal(t, true, summary(yesterday)["calories_known"])
	require.Nil(t, call("GET", "calendar?month="+yesterday.Format("2006-01"), "fixture", nil, 200)["items"].([]any)[0].(obj)["cover_file_id"])
	require.Equal(t, 0, *svc.CheckinStats(context.Background(), uid, 7).AvgCaloriesMax)
}

func TestJournalDesktop(t *testing.T) {
	if os.Getenv("LEFIT_JOURNAL_DESKTOP") != "1" {
		t.Skip("set LEFIT_JOURNAL_DESKTOP=1")
	}
	router, _, _, fid, life := fixture(t, sampleVision{})
	server := httptest.NewServer(router)
	defer server.Close()
	cmd := exec.Command("node", "scripts/journal-desktop.cjs", server.URL, fmt.Sprint(fid), fmt.Sprint(life))
	cmd.Dir = "../../../frontend"
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	require.NoError(t, cmd.Run())
}
