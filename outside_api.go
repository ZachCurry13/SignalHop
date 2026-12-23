package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
)

// outsideView is what the page sees: never the key, and only the host of the alert address.
type outsideView struct {
	Kind      string    `json:"kind"`
	LibURL    string    `json:"libUrl"`
	HasKey    bool      `json:"hasKey"`
	AlertHost string    `json:"alertHost"`
	Alerts    alertConf `json:"alerts"`
}

func (o *outside) view() outsideView {
	c := o.st.get()
	v := outsideView{Kind: c.Library.Kind, LibURL: c.Library.URL, HasKey: c.Library.Key != "", Alerts: c.Alerts}
	if u, err := url.Parse(c.Alerts.URL); err == nil && c.Alerts.URL != "" {
		v.AlertHost = u.Host
	}
	v.Alerts.URL = ""
	return v
}

func registerOutside(mux *http.ServeMux, o *outside) {
	reply := func(w http.ResponseWriter, err error) {
		if err != nil {
			jsonError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, o.view())
	}
	mux.HandleFunc("GET /api/outside", func(w http.ResponseWriter, _ *http.Request) { reply(w, nil) })
	mux.HandleFunc("POST /api/outside/library", func(w http.ResponseWriter, r *http.Request) {
		var req libraryConf
		if !readBody(w, r, &req) {
			return
		}
		if req.Kind == "" { // off: forget the server and its key
			reply(w, o.st.update(func(s *settings) { s.Library = libraryConf{} }))
			return
		}
		if req.Kind != "plex" && req.Kind != "jellyfin" && req.Kind != "emby" {
			reply(w, errors.New("pick Plex, Jellyfin or Emby"))
			return
		}
		addr, err := checkAddress(req.URL)
		if err == nil {
			err = checkKey(req.Key)
		}
		if err != nil {
			reply(w, err)
			return
		}
		if old := o.st.get().Library; req.Key == "" && old.Key != "" && old.Kind == req.Kind && old.URL != addr {
			reply(w, errors.New("the address changed, so enter the key again: a saved key is only sent where it was meant to go"))
			return
		}
		reply(w, o.st.update(func(s *settings) {
			if req.Key == "" && s.Library.Kind == req.Kind {
				req.Key = s.Library.Key // left blank: keep the saved key
			}
			s.Library = libraryConf{Kind: req.Kind, URL: addr, Key: req.Key}
		}))
	})
	mux.HandleFunc("POST /api/outside/alerts", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			alertConf
			Clear bool `json:"clear"`
		}
		if !readBody(w, r, &req) {
			return
		}
		if req.URL != "" {
			addr, err := checkAddress(req.URL)
			if err != nil {
				reply(w, err)
				return
			}
			req.URL = addr
		}
		reply(w, o.st.update(func(s *settings) {
			if req.URL == "" && !req.Clear {
				req.URL = s.Alerts.URL // left blank: keep the saved address
			}
			s.Alerts = req.alertConf
		}))
	})
	mux.HandleFunc("POST /api/outside/library/test", func(w http.ResponseWriter, r *http.Request) {
		n, err := o.refreshLibrary(r.Context(), false)
		if err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"libraries": n})
	})
	mux.HandleFunc("POST /api/outside/alerts/test", func(w http.ResponseWriter, r *http.Request) {
		if o.st.get().Alerts.URL == "" {
			jsonError(w, http.StatusBadRequest, "save an address first")
			return
		}
		if err := o.send(context.WithoutCancel(r.Context()), alertFailed, "test alert", "Alerts from SignalHop arrive here.", true); err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
