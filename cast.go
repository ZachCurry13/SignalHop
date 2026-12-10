package main

// Casting (AirPlay, Chromecast): the TV fetches the video itself and has no sign-in,
// so it gets a short-lived link to one session's video, and nothing else.

import (
	"net/http"
	"sync"
	"time"
)

const castTTL = 12 * time.Hour

type castLinks struct {
	mu    sync.Mutex
	links map[string]castLink // token -> session
}

type castLink struct {
	session string
	expires time.Time
}

func (c *castLinks) add(session string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for t, l := range c.links {
		if now.After(l.expires) {
			delete(c.links, t)
		}
	}
	tok := newID()
	c.links[tok] = castLink{session: session, expires: now.Add(castTTL)}
	return tok
}

func (c *castLinks) session(tok string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, ok := c.links[tok]
	if !ok || time.Now().After(l.expires) {
		return ""
	}
	return l.session
}

func registerCast(mux *http.ServeMux, m *manager) {
	c := &castLinks{links: map[string]castLink{}}
	mux.HandleFunc("POST /api/cast", func(w http.ResponseWriter, r *http.Request) {
		var req playRequest
		if !readBody(w, r, &req) {
			return
		}
		if !idRe.MatchString(req.Session) || m.get(req.Session) == nil {
			jsonError(w, http.StatusBadRequest, "start a channel first")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"playlist": "/cast/" + c.add(req.Session) + "/live.m3u8"})
	})
	mux.HandleFunc("OPTIONS /cast/{token}/{file}", func(w http.ResponseWriter, _ *http.Request) { // a player's CORS check
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Range")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /cast/{token}/{file}", func(w http.ResponseWriter, r *http.Request) {
		id := c.session(r.PathValue("token"))
		if id == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", "*") // Chromecast's player fetches from Google's receiver page
		serveHLS(w, r, m, id, r.PathValue("file"))
	})
}
