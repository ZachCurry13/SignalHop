package main

import (
	"context"
	"time"
)

// opening is a start that is still under way.
type opening struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// turn lets a viewer start one thing at a time: a newer pick ends the one still under way and
// waits until its tuner is free. Without it a few quick channel changes held every tuner
// themselves, and the last was refused. Call the function it returns once the start is over.
func (m *manager) turn(ctx context.Context, viewer string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	if viewer == "" { // a page from before 1.17, still open
		return ctx, cancel
	}
	me := &opening{cancel, make(chan struct{})}
	m.mu.Lock()
	prev := m.opening[viewer]
	m.opening[viewer] = me
	m.mu.Unlock()
	if prev != nil {
		prev.cancel()
		<-prev.done
	}
	return ctx, func() {
		cancel()
		close(me.done)
		m.mu.Lock()
		if m.opening[viewer] == me {
			delete(m.opening, viewer)
		}
		m.mu.Unlock()
	}
}

// touch marks a session as watched; false if it no longer exists.
func (m *manager) touch(id string) bool {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s != nil {
		s.touch()
	}
	return s != nil
}

// pausedHold is how long one keep-alive from a paused viewer holds the stream.
// Background tabs may only run timers once a minute, so 15 s is too short.
const pausedHold = 3 * time.Minute

// hold keeps a paused viewer's stream (and its tuner) for pausedHold.
func (m *manager) hold(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s != nil {
		s.lastHit.Store(time.Now().Add(pausedHold).UnixNano())
	}
}

// stop kills a session and waits briefly so its tuner is free before the next start.
func (m *manager) stop(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil {
		return
	}
	s.cancel()
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
	}
}

func (m *manager) stopAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.stop(id)
	}
}

func (m *manager) get(id string) *session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}
