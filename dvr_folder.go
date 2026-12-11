package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// When nothing writable is mounted at /recordings, the page offers the other folders
// mounted into the container (such as /media) and can record there instead. The choice
// is saved in /config; RECORDINGS_DIR, when set, still wins.

// notFolders are system places that are mounted but never a recordings folder.
var notFolders = []string{"/proc", "/sys", "/dev", "/etc", "/run", "/usr", "/lib", "/bin", "/sbin", "/var", "/tmp", "/root", "/home"}

// mountedFolders reads /proc/self/mounts' text and keeps the folders worth offering.
func mountedFolders(mounts string, skip []string, ok func(string) bool) []string {
	var out []string
	for _, line := range strings.Split(mounts, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		p := strings.ReplaceAll(f[1], `\040`, " ")
		if p == "/" || slices.Contains(out, p) || slices.Contains(skip, p) {
			continue
		}
		sys := false
		for _, n := range notFolders {
			sys = sys || p == n || strings.HasPrefix(p, n+"/")
		}
		for _, s := range skip {
			sys = sys || strings.HasPrefix(p, s+"/") // files mounted inside /config and the like
		}
		if !sys && ok(p) {
			out = append(out, p)
		}
	}
	return out
}

// canRecordIn says whether p is a folder SignalHop may write to, without creating it.
func canRecordIn(p string) bool {
	if fi, err := os.Stat(p); err != nil || !fi.IsDir() {
		return false
	}
	f, err := os.CreateTemp(p, ".signalhop-probe")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

// folderSkip lists the folders main uses for other things (config, HLS, the failed one).
var folderSkip []string

func foundFolders() []string {
	b, err := os.ReadFile("/proc/self/mounts")
	if err != nil {
		return nil
	}
	return mountedFolders(string(b), folderSkip, canRecordIn)
}

func registerFolderChoice(mux *http.ServeMux, st *store, m *manager) {
	mux.HandleFunc("POST /api/dvr/folder", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Path string }
		if !readBody(w, r, &req) {
			return
		}
		if !slices.Contains(foundFolders(), filepath.Clean(req.Path)) {
			jsonError(w, http.StatusBadRequest, "that folder is not one SignalHop found and can write to")
			return
		}
		if !st.saves() {
			jsonError(w, http.StatusConflict, "the choice cannot be saved: /config is not writable")
			return
		}
		if err := st.update(func(s *settings) { s.RecordingsDir = filepath.Clean(req.Path) }); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"restarting": "yes"})
		go restartSelf(m)
	})
}

// restartSelf runs SignalHop again in the same container, which picks up the saved
// folder; recording was off, so only viewers' streams stop, for a few seconds.
func restartSelf(m *manager) {
	time.Sleep(time.Second) // lets the answer reach the page
	m.stopAll()
	exe, err := os.Executable()
	if err == nil {
		log.Printf("Restarting to record in the folder chosen in the page")
		err = syscall.Exec(exe, os.Args, os.Environ())
	}
	log.Printf("could not restart (%v); restart the app to start recording", err)
}
