package journal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/checkin"
	"lefit/backend/internal/checkin/handler"
	"lefit/backend/internal/checkin/model"
	"lefit/backend/internal/checkin/repository"
	checkinsvc "lefit/backend/internal/checkin/service"
	"lefit/backend/internal/file"
	fh "lefit/backend/internal/file/handler"
	fr "lefit/backend/internal/file/repository"
	fs "lefit/backend/internal/file/service"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/platform/database"
)

type mockAI struct{ calls atomic.Int32 }

func (m *mockAI) PolishJournal(_ context.Context, _ string, f ai.JournalFacts) (string, error) {
	m.calls.Add(1)
	if f.Note == "timeout" {
		return "", context.DeadlineExceeded
	}
	return fmt.Sprintf("%d条饮食，%d张生活照", f.FoodRecords, f.Photos), nil
}

func setup(t *testing.T) (*gin.Engine, *gorm.DB, *mockAI, uint64, []uint64) {
	t.Helper()
	dsn := os.Getenv("LEFIT_PHASE10_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated migrated lefit_phase10_test")
	}
	cfg, err := mysql.ParseDSN(dsn)
	require.NoError(t, err)
	require.Equal(t, "lefit_phase10_test", cfg.DBName)
	db, err := database.Open(context.Background(), database.Options{DSN: dsn, MaxOpenConns: 8, MaxIdleConns: 2})
	require.NoError(t, err)
	pool, _ := db.DB()
	t.Cleanup(func() { pool.Close() })
	name := uuid.NewString()
	require.NoError(t, db.Exec("INSERT INTO users(username,email,password_hash) VALUES(?,?,?)", name, name+"@example.invalid", "!").Error)
	var uid uint64
	require.NoError(t, db.Raw("SELECT id FROM users WHERE username=?", name).Scan(&uid).Error)
	for range 4 {
		require.NoError(t, db.Exec("INSERT INTO files(owner_user_id,object_key,original_name,mime_type,size_bytes,kind,purpose) VALUES(?,?,'test.jpg','image/jpeg',100,'image','food_image')", uid, uuid.NewString()).Error)
	}
	var ids []uint64
	require.NoError(t, db.Raw("SELECT id FROM files WHERE owner_user_id=? ORDER BY id", uid).Scan(&ids).Error)
	for i, meal := range []string{"lunch", "dinner"} {
		require.NoError(t, db.Exec("INSERT INTO food_checkins(user_id,request_id,meal,occurred_at,checkin_date,total_calories_min,total_calories_max,original_file_id) VALUES(?,?,?,'2026-11-30 12:00:00','2026-11-30',120,140,?)", uid, uuid.NewString(), meal, ids[i]).Error)
		require.NoError(t, db.Exec(`INSERT INTO food_checkin_items(checkin_id,item_key,item_name,category,calories_min,calories_max,source,position_x,position_y)
 SELECT id,'0','米饭','food',120,140,'recognition',.32,.44 FROM food_checkins WHERE original_file_id=?`, ids[i]).Error)
	}
	router := gin.New()
	router.Use(middleware.RequestID(), middleware.ErrorHandler(slog.Default()), func(c *gin.Context) {
		switch c.GetHeader("Authorization") {
		case "Bearer fixture":
			c.Set(middleware.ContextUserIDKey, uid)
		case "Bearer other":
			c.Set(middleware.ContextUserIDKey, uid+1)
		}
	})
	r := router.Group("/api/v1")
	files := fs.New(fr.New(db), nil, nil, nil, fs.Options{}, nil)
	file.RegisterStickerRoutes(r, fh.New(files))
	checkin.RegisterRoutes(r, handler.New(checkinsvc.New(repository.New(db), nil, files, nil, checkinsvc.Options{}, nil)))
	m := &mockAI{}
	Register(r, db, m)
	return router, db, m, uid, ids
}

func TestJournalMySQL(t *testing.T) {
	router, db, m, uid, ids := setup(t)
	type obj = map[string]any
	send := func(method, path, user string, data any) (int, obj) {
		raw, _ := json.Marshal(data)
		req := httptest.NewRequest(method, "/api/v1/food/"+path, bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+user)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		var out struct {
			Data obj `json:"data"`
		}
		json.Unmarshal(resp.Body.Bytes(), &out)
		return resp.Code, out.Data
	}
	call := func(method, path string, p any, want int) obj {
		t.Helper()
		status, out := send(method, path, "fixture", p)
		require.Equal(t, want, status, path)
		return out
	}
	const day = "journal/2026-11-30"
	get := func() obj { return call("GET", day, nil, 200)["page"].(obj) }
	require.Zero(t, get()["version"])
	require.Len(t, call("GET", "journal?month=2026-11", nil, 200)["items"], 0)
	call("GET", "journal/2026-02-29", nil, 400)
	s, _ := send("GET", day, "", nil)
	require.Equal(t, 401, s)
	meals := call("GET", "checkins?date=2026-11-30", nil, 200)["items"].([]any)
	layers := []obj{}
	for i, id := range ids {
		l := obj{"id": fmt.Sprint(i), "file_id": id, "style": "cutout", "x": .34, "y": .7, "rotation": 15, "scale": 1.2, "z_index": i}
		if i < 2 {
			l["checkin_id"] = meals[i].(obj)["id"]
		}
		layers = append(layers, l)
	}
	layers = append(layers, obj{"id": "label", "content": "一页", "scale": 1, "z_index": 4})
	p := obj{"version": 0, "theme": "sky", "body": "private", "mood": "开心", "layers": layers}
	layers[0]["x"] = 1.1
	call("PUT", day, p, 400)
	layers[0]["x"] = .34
	call("PUT", "journal/2026-12-01", p, 404)
	s, _ = send("PUT", day, "other", obj{"theme": "mint", "layers": layers[2:]})
	require.Equal(t, 404, s)
	require.Equal(t, 1.0, call("PUT", day, p, 200)["version"])
	call("PUT", day, p, 409)
	page := get()
	require.Len(t, page["layers"], 5)
	require.Equal(t, "cutout", page["layers"].([]any)[2].(obj)["style"])
	require.Equal(t, .34, page["layers"].([]any)[2].(obj)["x"])
	_, other := send("GET", day, "other", nil)
	require.Empty(t, other["page"].(obj)["body"])
	require.Len(t, call("GET", "journal?month=2026-11", nil, 200)["items"], 1)
	info := obj{"original_file_id": ids[2], "sticker_style": "cutout"}
	sid := call("POST", "stickers", info, 200)["sticker"].(obj)["file_id"]
	require.Equal(t, sid, call("POST", "stickers", info, 200)["sticker"].(obj)["file_id"])
	repo := fr.New(db)
	for _, id := range []uint64{ids[2], uint64(sid.(float64))} {
		protected, err := repo.IsReferenced(context.Background(), id)
		require.NoError(t, err)
		require.True(t, protected)
	}
	orphans, err := repo.ListUnreferencedPrivateFiles(context.Background(), time.Now().Add(48*time.Hour), 1000)
	require.NoError(t, err)
	for _, o := range orphans {
		require.NotEqual(t, uid, o.OwnerUserID)
	}
	const aiPath = day + "/polish"
	for range 2 {
		require.Equal(t, "2条饮食，2张生活照", call("POST", aiPath, obj{"version": 1}, 200)["draft"])
		require.Empty(t, call("POST", aiPath, obj{"version": 1, "note": "timeout"}, 200)["draft"])
	}
	require.Equal(t, int32(2), m.calls.Load())
	page["layers"] = layers[1:]
	codes := make(chan int, 2)
	for range 2 {
		go func() { code, _ := send("PUT", day, "fixture", page); codes <- code }()
	}
	require.ElementsMatch(t, []int{200, 409}, []int{<-codes, <-codes})
	call("POST", aiPath, obj{"version": 1}, 409)
	require.Equal(t, 240.0, call("GET", "summary?date=2026-11-30", nil, 200)["total_calories_min"])
	call("DELETE", fmt.Sprintf("checkins/%.0f", meals[1].(obj)["id"]), nil, 200)
	require.Len(t, get()["layers"], 3)
	p["version"] = 2
	call("PUT", day, p, 404)
	require.NoError(t, db.Exec("UPDATE files SET deleted_at=NOW() WHERE id=?", ids[2]).Error)
	require.Len(t, get()["layers"], 2)
	// Put the surviving meal back, then correct it to another natural day.
	p["layers"] = []obj{layers[0], layers[3], layers[4]}
	call("PUT", day, p, 200)
	require.NoError(t, repository.New(db).Edit(context.Background(), uid, uint64(meals[0].(obj)["id"].(float64)), func(c *model.FoodCheckin) error {
		c.CheckinDate = "2026-11-29"
		c.OccurredAt = c.OccurredAt.AddDate(0, 0, -1)
		return nil
	}))
	require.Len(t, get()["layers"], 2)
	var linked int64
	require.NoError(t, db.Table("journal_layers").Where("checkin_id=?", meals[0].(obj)["id"]).Count(&linked).Error)
	require.Zero(t, linked)
	call("PUT", "journal/2026-12-01", obj{"theme": "mint", "body": "休息", "layers": []obj{}}, 200)
	call("PUT", "journal/2026-12-02", obj{"theme": "sky", "layers": layers[3:4]}, 200)
	require.Len(t, call("GET", "journal?month=2026-12", nil, 200)["items"], 2)
	require.Equal(t, "empty", call("GET", "summary?date=2026-12-02", nil, 200)["nutrition_status"])
	call("POST", "journal/2026-12-01/polish", obj{"version": 1}, 400)
}
func TestJournalValidation(t *testing.T) {
	layer := Layer{LayerID: "a", Scale: 1, Content: "note"}
	page := Page{Theme: "linen", Layers: []Layer{layer}}
	require.True(t, page.valid())
	page.Layers = append(page.Layers, layer)
	require.False(t, page.valid())
	page.Layers[1].LayerID = "b"
	page.Layers[1].Content = "  "
	require.False(t, page.valid())
	id := uint64(1)
	page.Layers[1] = Layer{LayerID: "b", Scale: 1, Style: "original", FileID: &id}
	require.True(t, page.valid())
	page.Layers[1].Style = "unknown"
	require.False(t, page.valid())
}
