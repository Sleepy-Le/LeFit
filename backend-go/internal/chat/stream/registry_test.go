package stream

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRegistryShutdownCancelsAndWaits(t *testing.T) {
	registry := NewRegistry()
	doneOne := make(chan struct{})
	doneTwo := make(chan struct{})
	cancelled := make(chan string, 2)

	releaseOne := registry.Register("m1", 1, func() {
		cancelled <- "m1"
		close(doneOne)
	}, doneOne)
	releaseTwo := registry.Register("m2", 2, func() {
		cancelled <- "m2"
		close(doneTwo)
	}, doneTwo)
	defer releaseOne()
	defer releaseTwo()

	require.Equal(t, 2, registry.Len())
	require.NoError(t, registry.Shutdown(context.Background()))
	require.Len(t, cancelled, 2)
	require.Equal(t, 2, registry.Len())
}

func TestRegistryShutdownHonorsTimeout(t *testing.T) {
	registry := NewRegistry()
	done := make(chan struct{})
	registry.Register("m1", 1, func() {}, done)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, registry.Shutdown(ctx), context.DeadlineExceeded)
}

func TestRegistryRegisterAfterShutdownCancelsImmediately(t *testing.T) {
	registry := NewRegistry()
	require.NoError(t, registry.Shutdown(context.Background()))

	done := make(chan struct{})
	cancelled := false
	release := registry.Register("m1", 1, func() {
		cancelled = true
		close(done)
	}, done)
	release()

	require.True(t, cancelled)
	require.Equal(t, 0, registry.Len())
}
