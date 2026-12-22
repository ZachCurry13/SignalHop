package main

import (
	"net/http"
	"sync"
)

// Warming the next favorite: when the household turns it on, a page that has been
// on a channel for a while asks for the next favorite to be kept ready, so changing
// to it starts at once. It only uses a tuner that is free, and gives it up as soon as
// anything else needs one, but devices outside SignalHop (the HDHomeRun app, a TV's own
// tuner app) cannot ask it to, so it is off unless turned on.
var warmMu sync.Mutex

func registerWarm(mux *http.ServeMux, dev *device, m *manager, enc *encoder, d *dvr, st *store) {
	mux.HandleFunc("POST /api/ready", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Channel, Quality string }
		if !readBody(w, r, &req) {
			return
		}
		if !st.get().Display.WarmNext || !qualities[req.Quality] || req.Quality == "antenna" || locks.allow(req.Channel, "") != nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !warmMu.TryLock() {
			w.WriteHeader(http.StatusNoContent) // one at a time
			return
		}
		defer warmMu.Unlock()
		if rep, err := dev.status(); err != nil || rep.InUse >= rep.Total {
			w.WriteHeader(http.StatusNoContent) // no free tuner: nothing to do
			return
		}
		opts, label, err := playSource(playRequest{Channel: req.Channel, Quality: req.Quality}, dev, d)
		if err != nil {
			jsonError(w, http.StatusBadRequest, err.Error())
			return
		}
		opts.HW = enc.on() && opts.Quality != "audio"
		m.mu.Lock()
		_, ready := m.ready[readyKey(label, opts)]
		m.mu.Unlock()
		if !ready {
			if s, err := m.play(r.Context(), label, opts); err == nil {
				m.park(s.id)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
