package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Signal history: each channel's daily signal while it was watched or recorded, for
// the last 60 days, to spot a channel getting worse (after a storm, a moved antenna).
// Kept in signal-history.json in the config folder; a damaged file is never overwritten.
type sigDay struct {
	N        int `json:"n"`
	Strength int `json:"strength"` // sums; divided by N when shown
	Quality  int `json:"quality"`
	Low      int `json:"low"` // lowest quality that day
}

type sigHistory struct {
	mu     sync.Mutex
	path   string
	days   map[string]map[string]*sigDay // channel -> day -> totals
	last   map[string]time.Time
	saved  time.Time
	broken bool
}

func openSigHistory(dir string) *sigHistory {
	h := &sigHistory{path: filepath.Join(dir, "signal-history.json"), days: map[string]map[string]*sigDay{}, last: map[string]time.Time{}}
	data, err := os.ReadFile(h.path)
	if err == nil {
		if err := json.Unmarshal(data, &h.days); err != nil {
			log.Printf("signal history: %s is damaged (%v); it is kept as is and not updated. Delete it to start a new history.", h.path, err)
			h.broken, h.days = true, map[string]map[string]*sigDay{}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		h.broken = true
	}
	return h
}

// add notes one reading of a tuned channel, at most once a minute per channel.
func (h *sigHistory) add(ch string, strength, quality int, now time.Time) {
	if ch == "" || strength <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if now.Sub(h.last[ch]) < time.Minute {
		return
	}
	h.last[ch] = now
	day := now.Format("2006-01-02")
	if h.days[ch] == nil {
		h.days[ch] = map[string]*sigDay{}
	}
	d := h.days[ch][day]
	if d == nil {
		d = &sigDay{Low: quality}
		h.days[ch][day] = d
	}
	d.N++
	d.Strength += strength
	d.Quality += quality
	d.Low = min(d.Low, quality)
	old := now.AddDate(0, 0, -60).Format("2006-01-02")
	for k := range h.days[ch] {
		if k < old {
			delete(h.days[ch], k)
		}
	}
	if !h.broken && now.Sub(h.saved) > 10*time.Minute {
		h.saved = now
		data, _ := json.Marshal(h.days)
		if err := os.WriteFile(h.path+".tmp", data, 0o600); err == nil {
			os.Rename(h.path+".tmp", h.path)
		}
	}
}

type sigDayView struct {
	Day      string `json:"day"`
	Strength int    `json:"strength"`
	Quality  int    `json:"quality"`
	Low      int    `json:"low"`
}

func (h *sigHistory) view(ch string) []sigDayView {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []sigDayView{}
	for day, d := range h.days[ch] {
		out = append(out, sigDayView{day, d.Strength / d.N, d.Quality / d.N, d.Low})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day < out[j].Day })
	return out
}

var signalLog *sigHistory

func registerSignalHistory(mux *http.ServeMux, dir string) {
	signalLog = openSigHistory(dir)
	mux.HandleFunc("GET /api/signal/history", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, signalLog.view(r.URL.Query().Get("channel")))
	})
}
