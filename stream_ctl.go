package main

import "time"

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
