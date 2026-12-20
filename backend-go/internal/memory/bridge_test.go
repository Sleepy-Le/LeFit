package memory

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"lefit/backend/internal/ai"
	"lefit/backend/internal/daily"
	"lefit/backend/internal/middleware"
	"lefit/backend/internal/privacy"
	"log/slog"
)

// Opt-in bidirectional HTTP test. Only the vector provider and login are
// fixtures. The Python process uses no application env file.
func TestMemoryBridge(t *testing.T) {
	python := os.Getenv("LEFIT_MEMORY_PYTHON")
	if python == "" {
		t.Skip("requires Python and isolated pgvector")
	}
	require.Contains(t, os.Getenv("LEFIT_PG_DSN"), "@127.0.0.1:")
	f := setup(t)
	internal := gin.New()
	internal.POST("/embeddings", func(c *gin.Context) {
		v := make([]float64, 1024)
		v[0] = 1
		c.JSON(200, gin.H{"data": []gin.H{{"embedding": v, "index": 0}}})
	})
	internal.Use(middleware.RequestID(), middleware.ErrorHandler(slog.Default()), middleware.InternalAuth(secret))
	privacy.Internal(internal, f.db)
	f.s.RegisterInternal(internal.Group(""))
	daily.RegisterInternal(internal.Group(""), daily.New(f.db, nil))
	server := httptest.NewServer(internal)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	py := exec.CommandContext(ctx, python, "-c", `
import sys,uvicorn,socket
from app.main import create_app
from app.config import Settings
settings=Settings(_env_file=None, internal_secret=sys.argv[2],model_api_key="local",
    model_base_url=sys.argv[1],embedding_api_key="fixture",embedding_base_url=sys.argv[1],
    go_internal_base_url=sys.argv[1],checkpointer_backend="memory",pg_pool_max=1)
app=create_app(settings,sticker_renderer=object())
sock=socket.socket()
sock.bind(("127.0.0.1",0))
print(sock.getsockname()[1],flush=True)
uvicorn.Server(uvicorn.Config(app,log_level="warning",access_log=False)).run(sockets=[sock])
`, server.URL, secret)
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
	client := ai.NewClient(addr, secret, 20*time.Second, nil)
	defer client.CloseIdleConnections()
	f.s.client = client
	ask := func(uid uint64, q string) string {
		var message string
		bound, err := privacy.Bind(ctx, f.db, uid)
		require.NoError(t, err)
		err = client.StreamChat(bound, ai.StreamRequest{RequestID: uuid.NewString(), UserID: uid, SessionID: 1, ThreadID: "test", UserMessageID: "u", AssistantMessageID: "a", Question: q, History: []ai.HistoryMessage{}}, func(event ai.Event) error {
			if event.Name == "result" {
				var v struct{ Content string }
				if err := json.Unmarshal(event.Data, &v); err != nil {
					return err
				}
				message = v.Content
			}
			return nil
		})
		require.NoError(t, err)
		return message
	}
	q := "最近总说没空的原因有哪些"
	decide := func(uid uint64, purpose, action string) {
		state, err := privacy.Current(f.db, uid)
		require.NoError(t, err)
		require.NoError(t, privacy.Change(f.db, uid, privacy.Decision{Version: privacy.Version, Revision: &state.Revision, Purpose: purpose, Action: action}))
	}
	for _, uid := range []uint64{f.a, f.b} {
		for _, p := range []string{"health", "ai", "memory"} {
			decide(uid, p, "grant")
		}
	}
	c := cmd("save", 1)
	c.Source = "feedback"
	c.Date = time.Now().In(zone).Format(time.DateOnly)
	c.Text = "没空，因为加班"
	c.Token = uuid.NewString()
	m := f.send(c).Items[0]
	f.drain()
	require.Contains(t, ask(f.a, q), "加班")
	require.NotContains(t, ask(f.b, q), "加班")
	edit := cmd("edit", 1)
	edit.ID = m.ID
	edit.Version = 1
	edit.Text = "没空，因为出差"
	f.send(edit)
	require.NotContains(t, ask(f.a, q), "加班")
	f.drain()
	require.Contains(t, ask(f.a, q), "出差")
	decide(f.a, "memory", "withdraw")
	require.NotContains(t, ask(f.a, q), "出差")
	require.Contains(t, ask(f.a, "上周训练几组"), "没有已结束")
	f.drain()
	require.Equal(t, "clean", f.call("Bearer a", path, nil, 200).Items[0].State)
	pref := "我以前说过喜欢什么训练？"
	decide(f.a, "memory", "grant")
	c = cmd("save", 3)
	c.Source = "preference"
	c.Date = time.Now().In(zone).Format(time.DateOnly)
	c.Text = "喜欢游泳训练"
	c.Token = uuid.NewString()
	f.send(c)
	f.drain()
	require.Contains(t, ask(f.a, pref), "游泳")
	require.NotContains(t, ask(f.b, pref), "游泳")
	decide(f.a, "memory", "withdraw")
	require.NotContains(t, ask(f.a, pref), "游泳")
	f.drain()
	decide(f.a, "memory", "grant")
	f.drain()
	page := f.call("Bearer a", path, nil, 200)
	for _, item := range page.Items {
		if item.Source == "preference" {
			del := cmd("delete", 5)
			del.ID = item.ID
			del.Version = item.Version
			f.send(del)
		}
	}
	require.NotContains(t, ask(f.a, pref), "游泳")
	f.drain()
	require.NotContains(t, ask(f.a, pref), "游泳")
}
