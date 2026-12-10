package main

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The recordings folder can be a whole media library: Rules and settings then
// pick its TV and movies folders. Saved recording paths are relative to the
// recordings folder, so recordings keep working when the choice changes.

// movieDir is where movies go; recordings from before this setting used Movies/.
func (s dvrSettings) movieDir() string {
	if s.MovieFolder == "" {
		return "Movies"
	}
	return s.MovieFolder
}

// place chooses where a finished recording goes: the full path, and the path to save in the job.
func (d *dvr) place(j *job, set dvrSettings) (final, saved string) {
	sub, rel := set.TVFolder, libraryPath(j)
	if r, ok := strings.CutPrefix(rel, "Movies"+string(filepath.Separator)); ok {
		sub, rel = set.movieDir(), r
	}
	if sub == "." {
		sub = ""
	}
	dir := filepath.Join(d.dir, sub)
	rel = freeName(dir, existingShow(dir, rel))
	saved = filepath.Join(sub, rel)
	return filepath.Join(d.dir, saved), saved
}

// folderIn checks a folder chosen in the page: inside the recordings folder, links
// included, and an existing folder. It returns the cleaned relative path ("." for the top).
func (d *dvr) folderIn(rel string) (string, error) {
	rel = filepath.Clean("/" + rel)[1:]
	if rel == "" {
		rel = "."
	}
	if !inside(d.dir, rel) {
		return "", errors.New("that folder is outside the library")
	}
	root, err := filepath.EvalSymlinks(d.dir)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(filepath.Join(d.dir, rel))
	if err != nil {
		return "", errors.New("no such folder")
	}
	if r, err := filepath.Rel(root, real); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", errors.New("that folder is outside the library")
	}
	if fi, err := os.Stat(real); err != nil || !fi.IsDir() {
		return "", errors.New("not a folder")
	}
	return rel, nil
}

type folderInfo struct {
	Name   string `json:"name"`
	Videos int    `json:"videos"`
	More   bool   `json:"more,omitempty"` // counting stopped early: at least Videos
}

var videoExt = map[string]bool{".mkv": true, ".mp4": true, ".m4v": true, ".avi": true, ".ts": true, ".mov": true, ".wmv": true, ".webm": true}

// countVideos counts video files under dir, stopping at the budget or the deadline.
func countVideos(ctx context.Context, dir string, budget int) (n int, more bool) {
	filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if budget--; budget < 0 || ctx.Err() != nil {
			more = true
			return filepath.SkipAll
		}
		if err == nil && e.IsDir() && p != dir && strings.HasPrefix(e.Name(), ".") {
			return filepath.SkipDir
		}
		if err == nil && !e.IsDir() && videoExt[strings.ToLower(filepath.Ext(p))] {
			n++
		}
		return nil
	})
	return n, more
}

func registerLibrary(mux *http.ServeMux, d *dvr) {
	mux.HandleFunc("GET /api/dvr/folders", func(w http.ResponseWriter, r *http.Request) {
		rel, err := d.folderIn(r.URL.Query().Get("path"))
		if err != nil {
			jsonError(w, http.StatusBadRequest, err.Error())
			return
		}
		entries, err := os.ReadDir(filepath.Join(d.dir, rel))
		if err != nil {
			jsonError(w, http.StatusInternalServerError, "cannot read that folder")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second) // big libraries: show what was counted
		defer cancel()
		list := []folderInfo{}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") || len(list) >= 500 {
				continue
			}
			if fi, err := os.Stat(filepath.Join(d.dir, rel, e.Name())); err != nil || !fi.IsDir() {
				continue
			}
			n, more := countVideos(ctx, filepath.Join(d.dir, rel, e.Name()), 20000)
			list = append(list, folderInfo{e.Name(), n, more})
		}
		sort.Slice(list, func(i, k int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[k].Name) })
		writeJSON(w, http.StatusOK, map[string]any{"path": rel, "folders": list})
	})
	mux.HandleFunc("POST /api/dvr/folders", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ TV, Movies string }
		if !readBody(w, r, &req) {
			return
		}
		tvDir, err := d.folderIn(req.TV)
		if err == nil {
			req.Movies, err = d.folderIn(req.Movies)
		}
		if err != nil {
			jsonError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := d.store.update(func(db *dvrDB) { db.Settings.TVFolder, db.Settings.MovieFolder = tvDir, req.Movies }); err != nil {
			jsonError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, d.view())
	})
}
