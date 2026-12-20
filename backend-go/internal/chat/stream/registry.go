package stream

import (
	"context"
	"sync"
)

type registryEntry struct {
	messageID string
	sessionID uint64
	cancel    context.CancelFunc
	done      <-chan struct{}
}

type Registry struct {
	mu      sync.Mutex
	entries map[string]*registryEntry
	closing bool
}

func NewRegistry() *Registry {
	return &Registry{entries: make(map[string]*registryEntry)}
}

// Register adds an active stream. If shutdown has already started, the stream
// is cancelled immediately and the returned release is a no-op.
func (r *Registry) Register(
	messageID string,
	sessionID uint64,
	cancel context.CancelFunc,
	done <-chan struct{},
) func() {
	if r == nil {
		return func() {}
	}
	r.mu.Lock()
	if r.closing {
		r.mu.Unlock()
		cancel()
		return func() {}
	}
	entry := &registryEntry{
		messageID: messageID,
		sessionID: sessionID,
		cancel:    cancel,
		done:      done,
	}
	r.entries[messageID] = entry
	r.mu.Unlock()

	return func() {
		r.mu.Lock()
		if current, ok := r.entries[messageID]; ok && current == entry {
			delete(r.entries, messageID)
		}
		r.mu.Unlock()
	}
}

func (r *Registry) Shutdown(ctx context.Context) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	r.closing = true
	entries := make([]*registryEntry, 0, len(r.entries))
	for _, entry := range r.entries {
		entries = append(entries, entry)
	}
	r.mu.Unlock()

	for _, entry := range entries {
		entry.cancel()
	}
	for _, entry := range entries {
		select {
		case <-entry.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (r *Registry) Len() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries)
}
