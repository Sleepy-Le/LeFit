package lifecycle

import "sync/atomic"

type DrainState struct {
	draining atomic.Bool
}

func (s *DrainState) BeginDrain() {
	if s != nil {
		s.draining.Store(true)
	}
}

func (s *DrainState) Draining() bool {
	return s != nil && s.draining.Load()
}
