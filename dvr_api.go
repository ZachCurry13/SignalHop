package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// dvrView is what the Recordings screen shows.
type dvrView struct {
	Enabled  bool        `json:"enabled"`
	Free     int64       `json:"free"`
	Used     int64       `json:"used"`
	Settings dvrSettings `json:"settings"`
	Jobs     []job       `json:"jobs"`
	Rules    []rule      `json:"rules"`
	Soon     *soonNotice `json:"soon,omitempty"`
}

func (d *dvr) view() dvrView {
	v := dvrView{Enabled: true, Free: d.freeSpace()}
	d.store.read(func(db *dvrDB) {
		v.Settings = db.Settings
		for _, j := range db.Jobs {
			v.Jobs = append(v.Jobs, *j)
			v.Used += j.Size
		}
		for _, r := range db.Rules {
			v.Rules = append(v.Rules, *r)
		}
	})
	sort.Slice(v.Jobs, func(a, b int) bool { return v.Jobs[a].Start < v.Jobs[b].Start })
	v.Soon = d.notice()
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
	mux.HandleFunc("GET /api/dvr", func(w http.ResponseWriter, _ *http.Request) {
		if d == nil {
			writeJSON(w, http.StatusOK, dvrView{})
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

	// Record one show from the guide, or the show on now. Details come from the guide, not the page.
	mux.HandleFunc("POST /api/dvr/record", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Channel string
			Start   int64 // 0: the show on now
		}
		if !readBody(w, r, &req) {
			return
		}
		reply(w, d.recordShow(req.Channel, req.Start))
	})
	mux.HandleFunc("POST /api/dvr/rules", func(w http.ResponseWriter, r *http.Request) {
		var req rule
		if !readBody(w, r, &req) {
			return
		}
		reply(w, d.addRule(req))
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
		var req struct{ Position float64 }
		if !readBody(w, r, &req) {
			return
		}
		id := r.PathValue("id")
		saveIgnoringDamage(d.store.update(func(db *dvrDB) {
			if j := db.job(id); j != nil && req.Position >= 0 {
				j.Position = req.Position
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
		req.PadBefore, req.PadAfter = clamp(req.PadBefore, 0, 30), clamp(req.PadAfter, 0, 60)
		reply(w, d.store.update(func(db *dvrDB) { db.Settings = req }))
	})
}

func clamp(n, lo, hi int) int { return max(lo, min(hi, n)) }

// deleteRecording removes a recording's files and its entry.
func (d *dvr) deleteRecording(id string) error {
	d.stopRecording(id)
	busy := false
	err := d.store.update(func(db *dvrDB) {
		kept := db.Jobs[:0]
		for _, j := range db.Jobs {
			if j.ID != id {
				kept = append(kept, j)
				continue
			}
			if j.Status == "processing" {
				kept = append(kept, j) // being converted; deleting now would race the worker
				busy = true
				continue
			}
			if j.File != "" && inside(d.dir, j.File) {
				os.Remove(filepath.Join(d.dir, j.File))
				os.Remove(filepath.Join(d.dir, strings.TrimSuffix(j.File, ".mkv")+".en.srt"))
			}
			if j.Raw != "" && inside(d.work, j.Raw) {
				os.Remove(filepath.Join(d.work, j.Raw))
			}
		}
		db.Jobs = kept
	})
	if err == nil && busy {
		err = errors.New("this recording is still being converted; delete it when it is done")
	}
	return err
}

// inside reports whether rel stays within root (no "..", not absolute).
func inside(root, rel string) bool {
	p, err := filepath.Rel(root, filepath.Join(root, rel))
	return err == nil && !filepath.IsAbs(rel) && p != ".." && !strings.HasPrefix(p, ".."+string(filepath.Separator))
}
