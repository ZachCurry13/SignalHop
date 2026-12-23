package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Downloading a recording to a phone: the library file as is, or a smaller copy
// (480p, made on the fly) for watching offline. One smaller copy is made at a time,
// since it keeps the CPU busy for about as long as the show runs at fast speed.
var shrinking = make(chan struct{}, 1)

// tickets let a browser download a locked channel's recording: the page gets one with the
// PIN, so the PIN itself is never part of an address.
var tickets = &castLinks{links: map[string]castLink{}}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9 ._-]+`)

func registerDownload(mux *http.ServeMux, d *dvr) {
	mux.HandleFunc("POST /api/dvr/jobs/{id}/ticket", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Pin string }
		if !readBody(w, r, &req) {
			return
		}
		id := r.PathValue("id")
		if err := locks.allowPlay(playRequest{Recording: id, Pin: req.Pin}, d); err != nil {
			jsonError(w, http.StatusForbidden, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"ticket": tickets.add(id)})
	})
	mux.HandleFunc("GET /api/dvr/jobs/{id}/download", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !jobIDRe.MatchString(id) {
			jsonError(w, http.StatusBadRequest, "bad id")
			return
		}
		if tickets.session(r.URL.Query().Get("ticket")) != id {
			if err := locks.allowPlay(playRequest{Recording: id}, d); err != nil {
				jsonError(w, http.StatusForbidden, err.Error())
				return
			}
		}
		path, growing, err := d.source(id)
		if err == nil && growing {
			err = fmt.Errorf("this recording is still being made; download it when it is done")
		}
		if err != nil {
			jsonError(w, http.StatusNotFound, err.Error())
			return
		}
		var title string
		d.store.read(func(db *dvrDB) {
			if j := db.job(id); j != nil {
				title = strings.TrimSpace(j.Title + " " + j.EpisodeNumber)
			}
		})
		name := strings.TrimSpace(unsafeName.ReplaceAllString(title, ""))
		if name == "" {
			name = "recording"
		}
		if r.URL.Query().Get("size") != "small" {
			f, err := os.Open(path)
			if err != nil {
				jsonError(w, http.StatusNotFound, "the recording's file is missing")
				return
			}
			defer f.Close()
			st, _ := f.Stat()
			ext := filepath.Ext(path) // clips are .mp4
			if ext != ".mp4" {
				ext = ".mkv"
			}
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+ext+`"`)
			http.ServeContent(w, r, name+ext, st.ModTime(), f)
			return
		}
		select {
		case shrinking <- struct{}{}:
			defer func() { <-shrinking }()
		default:
			jsonError(w, http.StatusConflict, "another smaller copy is being made; try again when it is done")
			return
		}
		cmd := exec.CommandContext(r.Context(), "ffmpeg", "-hide_banner", "-loglevel", "error", "-i", path,
			"-map", "0:v:0?", "-map", "0:a:0?", "-vf", "yadif=deint=interlaced,scale=-2:480", "-c:v", "libx264", "-preset", "veryfast", "-crf", "27",
			"-c:a", "aac", "-b:a", "96k", "-ac", "2", "-movflags", "frag_keyframe+empty_moov", "-f", "mp4", "pipe:1")
		var out tail
		cmd.Stdout, cmd.Stderr = w, &out
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+` (small).mp4"`)
		err = startLow(cmd)
		if err == nil {
			err = cmd.Wait()
		}
		if err != nil && r.Context().Err() == nil {
			log.Printf("download %s: smaller copy failed: %v: %s", id, err, out.b)
		}
	})
}
