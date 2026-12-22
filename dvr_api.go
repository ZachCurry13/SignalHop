package main

import (
	"maps"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode"
)

// dvrView is what the Recordings screen shows.
type dvrView struct {
	Enabled  bool            `json:"enabled"`
	Free     int64           `json:"free"`
	Used     int64           `json:"used"`
	Settings dvrSettings     `json:"settings"`
	Jobs     []job           `json:"jobs"`
	Rules    []rule          `json:"rules"`
	Soon     *soonNotice     `json:"soon,omitempty"`
	CC       map[string]bool `json:"cc"`              // saved recordings that have captions
	Off      string          `json:"off,omitempty"`   // why recording is off
	Found    []string        `json:"found,omitempty"` // other mounted folders it could record in (dvr_folder.go)
}

// dvrOff says why recording is off (openDVR), for the page.
var dvrOff string

func (d *dvr) view() dvrView {
	v := dvrView{Enabled: true, Free: d.freeSpace(), Jobs: []job{}, Rules: []rule{}} // [] when empty, never null
	d.store.read(func(db *dvrDB) {
		v.Settings = db.Settings
		for _, j := range db.Jobs {
			c := *j
			c.Positions = maps.Clone(j.Positions) // sent after the lock is let go
			v.Jobs = append(v.Jobs, c)
			v.Used += j.Size
		}
		for _, r := range db.Rules {
			v.Rules = append(v.Rules, *r)
		}
	})
	sort.Slice(v.Jobs, func(a, b int) bool { return v.Jobs[a].Start < v.Jobs[b].Start })
	v.Soon = d.notice()
	v.CC = d.captioned(v.Jobs)
	return v
}

// userText cleans a name typed in the page: no control characters, at most 60 characters.
func userText(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60])
	}
	return s
}

func registerDVR(mux *http.ServeMux, d *dvr) {
	registerDownload(mux, d)
	registerClip(mux, d)
	mux.HandleFunc("GET /api/dvr", func(w http.ResponseWriter, _ *http.Request) {
		if d == nil {
			writeJSON(w, http.StatusOK, dvrView{Jobs: []job{}, Rules: []rule{}, Off: dvrOff, Found: foundFolders()})
			return
		}
		writeJSON(w, http.StatusOK, d.view())
	})
	if d == nil {
		return
	}
	reply := func(w http.ResponseWriter, err error) {
		if err != nil {
			jsonError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, d.view())
	}
	registerLibrary(mux, d)
	registerSaid(mux, d)

	// Record one show from the guide, or the show on now. Details come from the guide, not the page.
	mux.HandleFunc("POST /api/dvr/record", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Channel string
			Start   int64  // 0: the show on now
			Session string // with Earlier: the viewing whose rewind buffer holds the earlier part
			Earlier int    // seconds of the buffer to save as a clip too; -1: back to the start of the show
		}
		if !readBody(w, r, &req) {
			return
		}
		err := d.recordShow(req.Channel, req.Start)
		if err == nil && req.Session != "" && req.Earlier != 0 {
			d.saveEarlier(req.Session, req.Channel, req.Earlier)
		}
		reply(w, err)
	})
	mux.HandleFunc("POST /api/dvr/rules", func(w http.ResponseWriter, r *http.Request) {
		var req rule
		if !readBody(w, r, &req) {
			return
		}
		reply(w, d.addRule(req))
	})
	mux.HandleFunc("PUT /api/dvr/rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		var req rule
		if !readBody(w, r, &req) {
			return
		}
		reply(w, d.editRule(r.PathValue("id"), req))
	})
	mux.HandleFunc("DELETE /api/dvr/rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		reply(w, d.store.update(func(db *dvrDB) {
			out := db.Rules[:0]
			for _, x := range db.Rules {
				if x.ID != id {
					out = append(out, x)
				}
			}
			db.Rules = out
			kept := db.Jobs[:0]
			for _, j := range db.Jobs {
				if !(j.Rule == id && j.Status == "scheduled") {
					kept = append(kept, j) // planned shows of the rule go; recordings stay
				}
			}
			db.Jobs = kept
		}))
	})
	// Cancel a planned show, or stop one that is recording (what was saved is kept).
	mux.HandleFunc("POST /api/dvr/jobs/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !jobIDRe.MatchString(id) {
			jsonError(w, http.StatusBadRequest, "bad id")
			return
		}
		d.stopRecording(id)
		reply(w, d.store.update(func(db *dvrDB) {
			if j := db.job(id); j != nil && j.Status == "scheduled" {
				j.Status = "cancelled"
			}
		}))
	})
	// Convert a failed recording again; its broadcast file was kept.
	mux.HandleFunc("POST /api/dvr/jobs/{id}/retry", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		queued := false
		err := d.store.update(func(db *dvrDB) {
			if j := db.job(id); j != nil && j.Status == "failed" && j.Raw != "" {
				j.Status, j.Error, queued = "processing", "", true
			}
		})
		if queued {
			d.queue <- id
		}
		reply(w, err)
	})
	mux.HandleFunc("DELETE /api/dvr/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !jobIDRe.MatchString(id) {
			jsonError(w, http.StatusBadRequest, "bad id")
			return
		}
		reply(w, d.deleteRecording(id))
	})
	mux.HandleFunc("POST /api/dvr/jobs/{id}/position", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Position float64
			Profile  string
		}
		if !readBody(w, r, &req) {
			return
		}
		id := r.PathValue("id")
		saveIgnoringDamage(d.store.update(func(db *dvrDB) {
			if j := db.job(id); j != nil && req.Position >= 0 {
				if profileRe.MatchString(req.Profile) {
					if j.Positions == nil {
						j.Positions = map[string]float64{}
					}
					j.Positions[req.Profile] = req.Position
				} else {
					j.Position = req.Position
				}
				if j.Watched == 0 && j.Length > 0 && req.Position >= j.Length-min(120, j.Length/10) { // near enough to the end
					j.Watched = time.Now().Unix()
				}
			}
		}))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/dvr/settings", func(w http.ResponseWriter, r *http.Request) {
		var req dvrSettings
		if !readBody(w, r, &req) {
			return
		}
		if req.Format != "av1" && req.Format != "original" {
			jsonError(w, http.StatusBadRequest, "format must be av1 or original")
			return
		}
		req.PadBefore, req.PadAfter = clamp(req.PadBefore, 0, 60), clamp(req.PadAfter, 0, 60)
		req.LowSpaceGB = clamp(req.LowSpaceGB, 1, 100000)
		reply(w, d.store.update(func(db *dvrDB) {
			req.TVFolder, req.MovieFolder = db.Settings.TVFolder, db.Settings.MovieFolder // set by /api/dvr/folders
			db.Settings = req
		}))
	})
}

func clamp(n, lo, hi int) int { return max(lo, min(hi, n)) }
