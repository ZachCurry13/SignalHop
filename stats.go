package main

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// Stats for nerds: what the broadcast sends and what SignalHop makes of it, for the
// stats box over the picture (web/stats.js). The phone's own side (what it plays,
// buffer, dropped frames) is measured in the page.

type videoInfo struct {
	Codec      string  `json:"codec"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Interlaced bool    `json:"interlaced"`
	FPS        float64 `json:"fps"`
}

type audioInfo struct {
	Codec    string `json:"codec"`
	Lang     string `json:"lang,omitempty"`
	Channels string `json:"channels"` // stereo, 5.1(side)…
	Hz       int    `json:"hz"`
	Kbps     int    `json:"kbps"`
}

type streamStats struct {
	Channel   string      `json:"channel"`
	Video     *videoInfo  `json:"video,omitempty"`
	Audio     []audioInfo `json:"audio"`
	Quality   string      `json:"quality"`
	GPU       bool        `json:"gpu"`
	Recording bool        `json:"recording"`        // plays a recording, not the tuner
	TunerByte int64       `json:"tunerBytes"`       // read from the tuner so far; the page works out the rate
	Rewind    int         `json:"rewind,omitempty"` // seconds kept for rewinding
}

var (
	videoRe = regexp.MustCompile(`Video: (\w+)[^,]*,.*?(\d{2,5})x(\d{2,5})`)
	fpsRe   = regexp.MustCompile(`([\d.]+) fps`)
	audioRe = regexp.MustCompile(`(?:\((\w+)\))?: Audio: (\w+)[^,]*, (\d+) Hz, ([^,]+),(?:[^,]*, (\d+) kb/s)?`)
)

// parseSource reads ffmpeg's input stream lines, for example
// "Stream #0:0[0x31]: Video: mpeg2video (Main), yuv420p(tv, top first), 1920x1080 [SAR 1:1 DAR 16:9], 29.97 fps".
func parseSource(lines []string) (*videoInfo, []audioInfo) {
	var v *videoInfo
	var a []audioInfo
	for _, l := range lines {
		if m := videoRe.FindStringSubmatch(l); m != nil && v == nil {
			w, _ := strconv.Atoi(m[2])
			h, _ := strconv.Atoi(m[3])
			v = &videoInfo{Codec: m[1], Width: w, Height: h,
				Interlaced: strings.Contains(l, "top first") || strings.Contains(l, "bottom first")}
			if f := fpsRe.FindStringSubmatch(l); f != nil {
				v.FPS, _ = strconv.ParseFloat(f[1], 64)
			}
		} else if m := audioRe.FindStringSubmatch(l); m != nil {
			hz, _ := strconv.Atoi(m[3])
			kb, _ := strconv.Atoi(m[5])
			a = append(a, audioInfo{Codec: m[2], Lang: m[1], Hz: hz, Channels: strings.TrimSpace(m[4]), Kbps: kb})
		}
	}
	return v, a
}

func (h *hub) feedBytes(channel string) int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	if f := h.feeds[channel]; f != nil {
		return f.bytes.Load()
	}
	return 0
}

func (m *manager) registerStats(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/stats", func(w http.ResponseWriter, r *http.Request) {
		s := m.get(r.URL.Query().Get("session"))
		if s == nil {
			jsonError(w, http.StatusNotFound, "nothing is playing")
			return
		}
		s.mu.Lock()
		src, o := s.source, s.opts
		s.mu.Unlock()
		st := streamStats{Channel: s.channel, Quality: o.Quality, GPU: o.HW, Recording: s.file, Rewind: s.keep, Audio: []audioInfo{}}
		st.Video, st.Audio = parseSource(src)
		if st.Audio == nil {
			st.Audio = []audioInfo{}
		}
		if !s.file {
			st.TunerByte = m.hub.feedBytes(s.channel)
		}
		writeJSON(w, http.StatusOK, st)
	})
}
