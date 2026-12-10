package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"sort"
)

// streamTag is a public name for a session: it can stop the stream but not
// watch it or keep it alive, so viewers can free each other's tuners.
func streamTag(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}

// label marks each busy tuner as a SignalHop recording, this viewer's ("me"),
// another SignalHop viewer's, or another app's (HDHomeRun app, a DVR). Matched by channel:
// shortcut: two SignalHop streams of one channel may be swapped between tuners; harmless.
func (m *manager) label(rep *tunerReport, me string, recording []string) {
	m.mu.Lock()
	var mine []*session
	for _, s := range m.sessions {
		if !s.file { // a viewer of a recording holds no tuner
			mine = append(mine, s)
		}
	}
	m.mu.Unlock()
	sort.Slice(mine, func(i, j int) bool { return mine[i].started.Before(mine[j].started) })
	for i := range rep.Tuners {
		t := &rep.Tuners[i]
		if !t.busy {
			continue
		}
		t.User = "other"
		if i := slices.Index(recording, t.Channel); i >= 0 {
			t.User = "recording"
			recording = slices.Delete(recording, i, i+1)
			continue
		}
		for k, s := range mine {
			if s != nil && s.channel == t.Channel {
				t.User, t.Stream, t.Since = "signalhop", streamTag(s.id), s.started.Unix()
				if s.id == me {
					t.User = "me"
				}
				mine[k] = nil
				break
			}
		}
	}
}

// stopTag stops the SignalHop stream with this tag; false if none.
func (m *manager) stopTag(tag string) bool {
	m.mu.Lock()
	var id string
	for _, s := range m.sessions {
		if streamTag(s.id) == tag {
			id = s.id
		}
	}
	m.mu.Unlock()
	if id == "" {
		return false
	}
	m.stop(id)
	return true
}

func registerUsage(mux *http.ServeMux, m *manager) {
	mux.HandleFunc("POST /api/tuner/stop", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Stream string }
		if !readBody(w, r, &req) {
			return
		}
		if !m.stopTag(req.Stream) {
			jsonError(w, http.StatusNotFound, "that stream has already stopped")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
