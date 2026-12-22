package main

// Keeping a channel ready: when a viewer leaves a live channel (changes channel,
// or closes the page or TV app), its stream keeps running for readyHold. Going
// back to it, or reopening right away, then starts instantly instead of waiting
// for the tuner and the encoder. A stream kept ready gives its tuner up as soon
// as anything else needs one.

import (
	"strconv"
	"time"
)

const readyHold = 45 * time.Second

// readyKey names what a stream plays; only live channels are kept ready.
func readyKey(label string, o encodeOpts) string {
	if o.File != "" || o.Quality == "antenna" {
		return ""
	}
	return label + "|" + o.Quality + "|" + strconv.Itoa(o.Audio) + "|" + strconv.FormatBool(o.HW)
}

// park keeps a stream running for readyHold instead of stopping it.
func (m *manager) park(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	if s == nil || s.readyKey == "" || s.ended.Load() {
		m.mu.Unlock()
		m.stop(id)
		return
	}
	if old, ok := m.ready[s.readyKey]; ok && old != id {
		if o := m.sessions[old]; o != nil {
			o.cancel() // one ready stream per channel is enough
		}
	}
	m.ready[s.readyKey] = id
	// reapIdle stops a stream m.idle after its last use; this pushes that to readyHold from now.
	s.lastHit.Store(time.Now().Add(readyHold - m.idle).UnixNano())
	m.mu.Unlock()
}

// unpark hands out a ready stream for key, if there is one.
func (m *manager) unpark(key string) *session {
	if key == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.ready[key]
	if !ok {
		return nil
	}
	delete(m.ready, key)
	s := m.sessions[id]
	if s == nil || s.ended.Load() {
		return nil
	}
	s.touch()
	return s
}

// dropReady stops every stream kept ready, so their tuners are free; it reports whether there were any.
func (m *manager) dropReady() bool {
	m.mu.Lock()
	var ids []string
	for k, id := range m.ready {
		ids = append(ids, id)
		delete(m.ready, k)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.stop(id)
	}
	return len(ids) > 0
}

// anyReady says whether some stream is only kept ready, so its tuner is there for the taking.
func (m *manager) anyReady() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.ready) > 0
}

// forgetReady drops a stopped stream from the ready list.
func (m *manager) forgetReady(s *session) {
	m.mu.Lock()
	if m.ready[s.readyKey] == s.id {
		delete(m.ready, s.readyKey)
	}
	m.mu.Unlock()
}
