package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	idRe      = regexp.MustCompile(`^[0-9a-f]{32}$`)
	hlsFileRe = regexp.MustCompile(`^(live\.m3u8|seg[0-9]+\.ts)$`)
	channelRe = regexp.MustCompile(`^[0-9]{1,4}(\.[0-9]{1,4})?$`)
)

const readyTimeout = 20 * time.Second

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// jsonError sends the reason as the page shows it: Go's error texts begin with a small letter.
func jsonError(w http.ResponseWriter, status int, msg string) {
	if msg != "" && msg[0] < utf8.RuneSelf {
		msg = strings.ToUpper(msg[:1]) + msg[1:]
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

type playRequest struct {
	Session string `json:"session"`
	Viewer  string `json:"viewer"` // any text of the page's own: a newer play with it ends one still opening
	Channel string `json:"channel"`
	Audio   int    `json:"audio"`
	Quality string `json:"quality"`

	Recording string  `json:"recording"` // play a recording instead of a channel
	Offset    float64 `json:"offset"`    // seconds into the recording
	Park      bool    `json:"park"`      // stop: keep the channel ready briefly (the page or TV app closed)
	Pin       string  `json:"pin"`       // for a locked channel (lock.go)
}

func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		jsonError(w, http.StatusBadRequest, "bad request body")
		return false
	}
	return true
}

func registerAPI(mux *http.ServeMux, dev *device, m *manager, enc *encoder, d *dvr) {
	m.registerStats(mux)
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
		if id := r.URL.Query().Get("paused"); idRe.MatchString(id) {
			m.hold(id)
		}
		rep, err := dev.status()
		if err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		rep.Version = version
		if signalLog != nil {
			for _, t := range rep.Tuners {
				signalLog.add(t.Channel, t.Strength, t.Quality, time.Now())
			}
		}
		var recording []string
		if d != nil {
			rep.Soon, recording = d.notice(), d.channelsRecording()
		}
		m.label(&rep, r.URL.Query().Get("me"), recording)
		writeJSON(w, http.StatusOK, rep)
	})

	mux.HandleFunc("POST /api/play", func(w http.ResponseWriter, r *http.Request) {
		var req playRequest
		if !readBody(w, r, &req) {
			return
		}
		if !qualities[req.Quality] || req.Audio < 0 || req.Audio > 15 {
			jsonError(w, http.StatusBadRequest, "quality must be high, mobile, audio or antenna")
			return
		}
		if err := locks.allowPlay(req, d); err != nil {
			jsonError(w, http.StatusForbidden, err.Error())
			return
		}
		opts, label, err := playSource(req, dev, d)
		if err != nil {
			jsonError(w, http.StatusBadRequest, err.Error())
			return
		}
		if idRe.MatchString(req.Session) {
			m.park(req.Session) // switching channels: keep the old one ready briefly; it yields its tuner when needed
		}
		opts.HW = req.Quality != "antenna" && req.Quality != "audio" && enc.on()
		ctx, done := m.turn(r.Context(), req.Viewer)
		defer done()
		s, err := m.play(ctx, label, opts)
		if err != nil && opts.HW && ctx.Err() == nil && !errors.Is(err, errTunersBusy) {
			log.Printf("hardware encoding failed (%v); trying again without it", err)
			opts.HW = false
			s, err = m.play(ctx, label, opts)
		}
		if err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		m.mu.Lock()
		s.device = deviceName(r.UserAgent())
		m.mu.Unlock()
		resp := map[string]any{"session": s.id, "tracks": s.audioTracks()}
		if opts.Quality != "antenna" {
			resp["playlist"] = "/hls/" + s.id + "/live.m3u8"
			resp["rewind"] = opts.Keep
			resp["age"] = s.age()
		}
		writeJSON(w, http.StatusOK, resp)
	})

	// Also called by navigator.sendBeacon when the page closes.
	mux.HandleFunc("POST /api/stop", func(w http.ResponseWriter, r *http.Request) {
		var req playRequest
		if !readBody(w, r, &req) {
			return
		}
		switch {
		case !idRe.MatchString(req.Session):
		case req.Park:
			m.park(req.Session)
		default:
			m.stop(req.Session)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /hls/{id}/{file}", func(w http.ResponseWriter, r *http.Request) {
		serveHLS(w, r, m, r.PathValue("id"), r.PathValue("file"))
	})
	registerCast(mux, m)
}

// serveHLS sends a session's playlist or video chunk; each request keeps the session alive.
func serveHLS(w http.ResponseWriter, r *http.Request, m *manager, id, file string) {
	s := m.get(id)
	if !idRe.MatchString(id) || !hlsFileRe.MatchString(file) || s == nil {
		http.NotFound(w, r)
		return
	}
	s.touch()
	if file == "live.m3u8" {
		delay, _ := strconv.Atoi(r.URL.Query().Get("delay"))
		b, err := s.livePlaylist(max(0, delay))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(b)
		return
	}
	w.Header().Set("Content-Type", "video/mp2t")
	http.ServeFile(w, r, filepath.Join(s.dir, file))
}

// playSource decides what a play request plays: a recording, or a channel from the tuner.
func playSource(req playRequest, dev *device, d *dvr) (encodeOpts, string, error) {
	o := encodeOpts{Quality: req.Quality, Audio: req.Audio, Keep: ramKeep}
	if d != nil {
		o.Keep = diskKeep
	}
	if req.Quality == "antenna" {
		o.Keep = 0
	}
	if req.Recording != "" {
		if d == nil || !jobIDRe.MatchString(req.Recording) || req.Quality == "antenna" {
			return o, "", errors.New("no such recording")
		}
		path, growing, err := d.source(req.Recording)
		o.File, o.Follow, o.Start = path, growing, max(0, req.Offset)
		return o, "rec:" + req.Recording, err
	}
	if !channelRe.MatchString(req.Channel) || !dev.hasChannel(req.Channel) {
		return o, "", errors.New("unknown channel")
	}
	return o, req.Channel, nil // while it is being recorded, the viewer shares the recording's tuner (tunerhub.go)
}
