package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"time"
)

// encoder tracks whether GPU (VAAPI) encoding works here and whether it is switched on.
// It ships off: the switch only appears once a test encode on the GPU has succeeded.
type encoder struct {
	store *store

	mu        sync.Mutex
	available bool
	note      string
}

// detect runs a one-second test encode on the GPU, if there is one.
func (e *encoder) detect() {
	note, ok := "No GPU passed to the app.", false
	if _, err := os.Stat(vaapiDevice); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error",
			"-vaapi_device", vaapiDevice, "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30", "-t", "1",
			"-vf", "format=nv12,hwupload", "-c:v", "h264_vaapi", "-f", "null", "-").CombinedOutput()
		if err != nil {
			note = "A GPU was found but the test encode failed, so it stays off."
			log.Printf("hardware encoding test failed: %v %s", err, firstLine(out))
		} else {
			note, ok = "GPU found and tested OK.", true
		}
	}
	e.mu.Lock()
	e.available, e.note = ok, note
	e.mu.Unlock()
	log.Printf("Hardware encoding: %s", note)
}

func firstLine(b []byte) string {
	for i, c := range b {
		if c == '\n' {
			return string(b[:i])
		}
	}
	return string(b)
}

// on reports whether new streams should use the GPU.
func (e *encoder) on() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.available && e.store.get().HWEncode
}

func (e *encoder) state() map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()
	return map[string]any{"available": e.available, "note": e.note, "on": e.available && e.store.get().HWEncode, "saves": e.store.saves()}
}

func (e *encoder) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/encoder", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, e.state())
	})
	mux.HandleFunc("POST /api/encoder", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ On bool }
		if !readBody(w, r, &req) {
			return
		}
		if req.On && !e.state()["available"].(bool) {
			jsonError(w, http.StatusConflict, "No working GPU was found.")
			return
		}
		if err := e.store.update(func(s *settings) { s.HWEncode = req.On }); err != nil {
			log.Printf("Hardware encoding choice %v", err)
		}
		writeJSON(w, http.StatusOK, e.state())
	})
}
