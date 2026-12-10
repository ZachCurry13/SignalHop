package main

import (
	"context"
	"log"
	"time"
)

// reapIdle stops sessions nobody has fetched from within m.idle.
func (m *manager) reapIdle() {
	cutoff := time.Now().Add(-m.idle).UnixNano()
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.sessions {
		s.prune()
		if s.lastHit.Load() < cutoff {
			log.Printf("stream %s: idle, stopping", id[:8])
			s.cancel()
		}
	}
}

func (m *manager) reapLoop(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.reapIdle()
		}
	}
}

// lingerAfterEnd keeps a finished recording's chunks until its viewer stops fetching them.
func (m *manager) lingerAfterEnd(ctx context.Context, s *session) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if time.Since(time.Unix(0, s.lastHit.Load())) > m.idle {
				return
			}
		}
	}
}
