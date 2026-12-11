package main

import (
	"net/http"
	"os"
	"strings"
	"unicode/utf8"
)

// Search what was said: the captions (broadcast or AI) of saved recordings.

type saidHit struct {
	ID    string  `json:"id"`
	Title string  `json:"title"`
	At    float64 `json:"at"` // seconds into the recording
	Text  string  `json:"text"`
}

const saidMax = 100

// said finds caption lines containing q, newest recordings first.
func (d *dvr) said(q string) []saidHit {
	q = strings.ToLower(q)
	var jobs []job
	d.store.read(func(db *dvrDB) {
		for i := len(db.Jobs) - 1; i >= 0; i-- {
			if j := db.Jobs[i]; j.Status == "done" && j.File != "" {
				jobs = append(jobs, *j)
			}
		}
	})
	hits := []saidHit{}
	for _, j := range jobs {
		data, err := readSmall(d.srtPath(j), 5<<20)
		if err != nil {
			continue
		}
		for _, c := range parseSRT(string(data)) {
			if strings.Contains(strings.ToLower(c.T), q) {
				hits = append(hits, saidHit{j.ID, j.Title, c.S, c.T})
				if len(hits) >= saidMax {
					return hits
				}
			}
		}
	}
	return hits
}

// captioned lists the saved recordings that have a captions file.
func (d *dvr) captioned(jobs []job) map[string]bool {
	cc := map[string]bool{}
	for _, j := range jobs {
		if j.Status == "done" && j.File != "" {
			if _, err := os.Stat(d.srtPath(j)); err == nil {
				cc[j.ID] = true
			}
		}
	}
	return cc
}

func registerSaid(mux *http.ServeMux, d *dvr) {
	mux.HandleFunc("GET /api/dvr/said", func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if n := utf8.RuneCountInString(q); n < 3 || n > 100 {
			jsonError(w, http.StatusBadRequest, "search for 3 to 100 letters")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"hits": d.said(q)})
	})
}
