package stream

import (
	"context"
	"time"
)

func HeartbeatLoop(
	ctx context.Context,
	writer *Writer,
	cancel context.CancelFunc,
	done <-chan struct{},
	interval time.Duration,
) {
	if interval <= 0 {
		interval = 15 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
			if err := writer.Heartbeat(); err != nil {
				cancel()
				return
			}
		}
	}
}
