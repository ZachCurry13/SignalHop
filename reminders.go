package main

import (
	"net/http"
	"time"
)

// Reminders: "this show starts in 10 minutes", shown on every SignalHop page and TV
// that is open at the time. Kept in settings.json; past ones are dropped.
type reminder struct {
	Channel string `json:"channel"`
	Start   int64  `json:"start"`
	Title   string `json:"title"`
}

func registerReminders(mux *http.ServeMux, st *store, g *guide) {
	upcoming := func() []reminder {
		out := []reminder{}
		now := time.Now().Unix()
		for _, r := range st.get().Reminders {
			if r.Start > now-600 { // keep for 10 minutes after the start, so late pages still see it
				out = append(out, r)
			}
		}
		return out
	}
	mux.HandleFunc("GET /api/reminders", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, upcoming())
	})
	mux.HandleFunc("POST /api/reminders", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Channel string `json:"channel"`
			Start   int64  `json:"start"`
			Remove  bool   `json:"remove"`
		}
		if !readBody(w, r, &req) {
			return
		}
		list := upcoming()
		kept := list[:0]
		for _, x := range list {
			if x.Channel != req.Channel || x.Start != req.Start {
				kept = append(kept, x)
			}
		}
		if !req.Remove {
			p, ok := g.lookup(req.Channel, req.Start)
			if !ok || p.Start <= time.Now().Unix() {
				jsonError(w, http.StatusBadRequest, "that show is not coming up in the guide")
				return
			}
			if len(kept) >= 50 {
				jsonError(w, http.StatusBadRequest, "50 reminders at most")
				return
			}
			kept = append(kept, reminder{Channel: req.Channel, Start: p.Start, Title: p.Title})
		}
		if err := st.update(func(s *settings) { s.Reminders = kept }); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, kept)
	})
}
