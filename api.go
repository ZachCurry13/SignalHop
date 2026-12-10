package main

import (
	"encoding/json"
	"log"
	"net/http"
	"path/filepath"
	"regexp"
	"time"
)

var (
	idRe      = regexp.MustCompile(`^[0-9a-f]{32}$`)
	hlsFileRe = regexp.MustCompile(`^(index\.m3u8|seg[0-9]+\.ts)$`)
	channelRe = regexp.MustCompile(`^[0-9]{1,4}(\.[0-9]{1,4})?$`)
)

const readyTimeout = 20 * time.Second

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

type playRequest struct {
	Session string `json:"session"`
	Channel string `json:"channel"`
	Audio   int    `json:"audio"`
	Quality string `json:"quality"`
}

func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		jsonError(w, http.StatusBadRequest, "bad request body")
		return false
	}
	return true
}

func registerAPI(mux *http.ServeMux, dev *device, m *manager, enc *encoder) {
	mux.HandleFunc("GET /api/channels", func(w http.ResponseWriter, r *http.Request) {
		list, err := dev.channels(r.URL.Query().Get("refresh") == "1")
		if err != nil && list == nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		resp := map[string]any{"channels": list}
		if err != nil {
			resp["warning"] = "Refresh failed, showing the saved list: " + err.Error()
		}
		writeJSON(w, http.StatusOK, resp)
	})

	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		if id := r.URL.Query().Get("keep"); idRe.MatchString(id) {
			m.touch(id) // the Antenna screen keeps its tune-only stream alive by polling
		}
		rep, err := dev.status()
		if err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		m.label(&rep, r.URL.Query().Get("me"))
		writeJSON(w, http.StatusOK, rep)
	})

	mux.HandleFunc("POST /api/play", func(w http.ResponseWriter, r *http.Request) {
		var req playRequest
		if !readBody(w, r, &req) {
			return
		}
		if !qualities[req.Quality] || req.Audio < 0 || req.Audio > 15 {
			jsonError(w, http.StatusBadRequest, "quality must be high, mobile or antenna")
			return
		}
		if !channelRe.MatchString(req.Channel) || !dev.hasChannel(req.Channel) {
			jsonError(w, http.StatusBadRequest, "unknown channel")
			return
		}
		if idRe.MatchString(req.Session) {
			m.stop(req.Session) // switching channels: free this viewer's tuner first
		}
		opts := encodeOpts{Quality: req.Quality, Audio: req.Audio, HW: req.Quality != "antenna" && enc.on()}
		s, err := m.play(req.Channel, opts)
		if err != nil && opts.HW {
			log.Printf("hardware encoding failed (%v); trying again without it", err)
			opts.HW = false
			s, err = m.play(req.Channel, opts)
		}
		if err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		resp := map[string]any{"session": s.id, "tracks": s.audioTracks()}
		if opts.Quality != "antenna" {
			resp["playlist"] = "/hls/" + s.id + "/index.m3u8"
		}
		writeJSON(w, http.StatusOK, resp)
	})

	// Also called by navigator.sendBeacon when the page closes.
	mux.HandleFunc("POST /api/stop", func(w http.ResponseWriter, r *http.Request) {
		var req playRequest
		if !readBody(w, r, &req) {
			return
		}
		if idRe.MatchString(req.Session) {
			m.stop(req.Session)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /hls/{id}/{file}", func(w http.ResponseWriter, r *http.Request) {
		id, file := r.PathValue("id"), r.PathValue("file")
		if !idRe.MatchString(id) || !hlsFileRe.MatchString(file) || !m.touch(id) {
			http.NotFound(w, r)
			return
		}
		if filepath.Ext(file) == ".m3u8" {
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			w.Header().Set("Cache-Control", "no-cache")
		} else {
			w.Header().Set("Content-Type", "video/mp2t")
		}
		http.ServeFile(w, r, filepath.Join(m.root, id, file))
	})
}
