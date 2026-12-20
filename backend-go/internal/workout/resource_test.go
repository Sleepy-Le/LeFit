package workout

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"lefit/backend/internal/chat/dto"
	"lefit/backend/internal/chat/repository"
	"lefit/backend/internal/chat/service"
	"lefit/backend/internal/checkin"
	ch "lefit/backend/internal/checkin/handler"
	cr "lefit/backend/internal/checkin/repository"
	cs "lefit/backend/internal/checkin/service"
	"lefit/backend/internal/daily"
	"lefit/backend/internal/journal"
	"lefit/backend/internal/pose"
	ph "lefit/backend/internal/pose/handler"
	pr "lefit/backend/internal/pose/repository"
	ps "lefit/backend/internal/pose/service"
	"testing"
	"time"
)

func desktopRoutes(t *testing.T, f *fixture) uint64 {
	r := f.router.Group("/api/v1")
	journal.Register(r, f.db, nil)
	daily.Register(r, daily.New(f.db, nil))
	pose.RegisterRoutes(r, ph.New(ps.New(pr.New(f.db), nil)))
	checkin.RegisterRoutes(r, ch.New(cs.New(cr.New(f.db), nil, nil, nil, cs.Options{}, nil)))
	var id uint64
	require.NoError(t, f.db.Raw("SELECT equipment_id FROM equipment_exercises WHERE exercise_id=?", f.from).Scan(&id).Error)
	require.Positive(t, id)
	return id
}

func TestResourceMySQL(t *testing.T) {
	f := agentFixtureAt(t, time.Date(2026, 12, 7, 0, 5, 0, 0, shanghai))
	ctx := context.Background()
	equipment := desktopRoutes(t, f)
	require.NoError(t, f.db.Exec("INSERT INTO journal_pages(user_id,journal_date,body,draft,mood,theme,version) VALUES(?,'2026-12-07','private','private','','linen',1)", f.uid).Error)
	var page, report, degraded uint64
	require.NoError(t, f.db.Raw("SELECT id FROM journal_pages WHERE user_id=?", f.uid).Scan(&page).Error)
	for status, id := range map[string]*uint64{"complete": &report, "degraded": &degraded} {
		require.NoError(t, f.db.Raw("SELECT p.id FROM pose_reports p JOIN pose_sessions s ON p.session_id=s.id WHERE s.user_id=? AND p.data_status=?", f.uid, status).Scan(id).Error)
	}
	v := f.calendar()
	require.NotEmpty(t, v.Advice)
	slot := v.Slots[0].ID
	refs := []dto.Resource{{Kind: "journal", ID: page, Version: 1}, {Kind: "pose", ID: report}, {Kind: "cycle", ID: slot, Key: v.Advice[slot].Key}, {Kind: "equipment", ID: equipment}}
	svc := service.New(repository.New(f.db), nil, nil).WithResources(f.svc.ResourceFacts)
	session, err := svc.CreateSession(ctx, f.uid)
	require.NoError(t, err)
	other, err := svc.CreateSession(ctx, f.other)
	require.NoError(t, err)
	for i, r := range refs {
		req := dto.SendMessageRequest{MessageID: uuid.NewString(), Content: "核对", Resource: &r}
		if i < 3 {
			_, err = svc.PrepareStream(ctx, f.other, other.ID, "test", req)
			require.Error(t, err)
		}
		in, err := svc.PrepareStream(ctx, f.uid, session.ID, "test", req)
		require.NoError(t, err)
		require.Contains(t, in.Resource.Summary, []string{"300–350", "膝内扣", "测试替代", "test"}[i])
		require.NotContains(t, in.Resource.Summary, "private")
		if i == 1 {
			require.Equal(t, "2026-12-07", in.Resource.Date)
		}
		in.Close()
		require.NoError(t, f.db.Exec("UPDATE chat_messages SET status='completed' WHERE id=?", in.AssistantMessage.ID).Error)
		replay, err := svc.PrepareStream(ctx, f.uid, session.ID, "test", req)
		require.NoError(t, err)
		require.True(t, replay.Replay)
		req.Resource = nil
		_, err = svc.PrepareStream(ctx, f.uid, session.ID, "test", req)
		require.Error(t, err)
	}
	require.NoError(t, f.db.Exec("UPDATE equipment SET status='draft' WHERE id=?", equipment).Error)
	for _, r := range []dto.Resource{{Kind: "journal", ID: page, Version: 2}, {Kind: "pose", ID: degraded}, {Kind: "cycle", ID: slot, Key: "old"}, refs[3], {Kind: "unknown", ID: 1}, {Kind: "pose", ID: 0}} {
		x, err := f.svc.ResourceFacts(ctx, f.uid, r)
		require.NoError(t, err)
		require.Nil(t, x)
	}
	require.Equal(t, v.History, f.calendar().History)
}

func TestResourceWire(t *testing.T) {
	var req dto.SendMessageRequest
	require.Error(t, json.Unmarshal([]byte(`{"resource":{"kind":"pose","id":9,"user_id":2}}`), &req))
	require.Error(t, json.Unmarshal([]byte(`{"resource":{"kind":"pose","id":9,"summary":"forged"}}`), &req))
	require.NoError(t, json.Unmarshal([]byte(`{"resource":{"kind":"pose","id":9}}`), &req))
	require.Equal(t, dto.Resource{Kind: "pose", ID: 9}, *req.Resource)
}
