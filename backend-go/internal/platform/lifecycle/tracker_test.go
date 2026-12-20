package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTrackerShutdownCancelsAndWaits(t *testing.T) {
	tracker := NewTracker()
	started := make(chan struct{})
	stopped := make(chan struct{})

	tracker.Go(func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		close(stopped)
	})
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, tracker.Shutdown(ctx))
	select {
	case <-stopped:
	default:
		t.Fatal("tracked task did not stop")
	}
}

func TestTrackerRejectsWorkAfterShutdown(t *testing.T) {
	tracker := NewTracker()
	require.NoError(t, tracker.Shutdown(context.Background()))

	called := make(chan struct{}, 1)
	tracker.Go(func(context.Context) { called <- struct{}{} })
	select {
	case <-called:
		t.Fatal("tracked task started after shutdown")
	case <-time.After(10 * time.Millisecond):
	}
}
