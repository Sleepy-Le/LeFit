package memory

import (
	"context"
	"github.com/stretchr/testify/require"
	"lefit/backend/internal/ai"
	"lefit/backend/internal/privacy"
	"testing"
	"time"
)

type pausedIndex struct {
	sent    chan ai.MemoryJob
	unblock chan struct{}
}

func (i *pausedIndex) SyncMemory(ctx context.Context, j ai.MemoryJob) error {
	select {
	case i.sent <- j:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-i.unblock:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func TestPrivacyRevokesInFlightIndex(t *testing.T) {
	f := setup(t)
	set := func(p, a string) {
		s, err := privacy.Current(f.db, f.a)
		require.NoError(t, err)
		require.NoError(t, privacy.Change(f.db, f.a, privacy.Decision{Purpose: p, Action: a, Version: privacy.Version, Revision: &s.Revision}))
	}
	for _, p := range []string{"health", "ai", "memory"} {
		set(p, "grant")
	}
	f.exec("INSERT INTO memories(user_id,consent,source,source_id,date_from,date_to,content,state) VALUES(?,1,'feedback','fixture','2026-12-01','2026-12-01','fixture','retry')", f.a)
	stub := &pausedIndex{make(chan ai.MemoryJob, 2), make(chan struct{})}
	svc := New(f.db, stub).WithPrivacy()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := svc.process(ctx); done <- err }()
	select {
	case first := <-stub.sent:
		require.False(t, first.Remove)
	case <-ctx.Done():
		t.Fatal("no sync request")
	}
	set("ai", "withdraw")
	close(stub.unblock)
	require.NoError(t, <-done)
	var state string
	require.NoError(t, f.db.Table("memories").Select("state").Where("user_id=?", f.a).Scan(&state).Error)
	require.Equal(t, "pending", state)
	busy, err := svc.process(ctx)
	require.NoError(t, err)
	require.True(t, busy)
	require.Len(t, stub.sent, 1)
	last := <-stub.sent
	require.True(t, last.Remove)
	require.EqualValues(t, 2, last.Consent)
	require.NoError(t, f.db.Table("memories").Select("state").Where("user_id=?", f.a).Scan(&state).Error)
	require.Equal(t, "clean", state)
}

func TestPrivacyConcurrentFirstMemories(t *testing.T) {
	f := setup(t)
	for _, uid := range []uint64{f.a, f.b} {
		for _, p := range []string{"health", "ai", "memory"} {
			s, err := privacy.Current(f.db, uid)
			require.NoError(t, err)
			require.NoError(t, privacy.Change(f.db, uid, privacy.Decision{Purpose: p, Action: "grant", Version: privacy.Version, Revision: &s.Revision}))
		}
	}
	start := make(chan struct{})
	errs := make(chan error, 2)
	for _, uid := range []uint64{f.a, f.b} {
		go func(id uint64) {
			<-start
			c := cmd("save", 1)
			c.Source = "feedback"
			c.Date = time.Now().In(zone).Format(time.DateOnly)
			c.Text = "fixture"
			c.Token = "d77b9e3f-c157-42f8-8702-e2ad7fc8ba63"
			errs <- f.s.change(context.Background(), id, c)
		}(uid)
	}
	close(start)
	require.NoError(t, <-errs)
	require.NoError(t, <-errs)
}
