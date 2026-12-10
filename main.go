// SignalHop: a browser live-TV player for an HDHomeRun tuner.
package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"syscall"
	"time"
)

//go:embed web
var webFS embed.FS

const idleTimeout = 15 * time.Second

func main() {
	host := os.Getenv("HDHR_IP")
	if err := validHost(host); err != nil {
		log.Fatalf("HDHR_IP: %v", err)
	}
	port := envOr("PORT", "8080")
	hlsDir := envOr("HLS_DIR", "/tmp/hls")
	checkWritable(hlsDir)

	dev := newDevice(host)
	streams := newManager(hlsDir, dev, idleTimeout)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go streams.reapLoop(ctx, 3*time.Second)

	web, _ := fs.Sub(webFS, "web")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "ok") })
	registerAPI(mux, dev, streams)
	mux.Handle("GET /", http.FileServerFS(web))

	gate := newAuth(os.Getenv("SIGNALHOP_USERNAME"), os.Getenv("SIGNALHOP_PASSWORD"), web)
	srv := &http.Server{Addr: ":" + port, Handler: gate.wrap(mux), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		streams.stopAll() // frees the tuners before exit
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shut)
	}()
	log.Printf("SignalHop listening on :%s, tuner at %s", port, host)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// shortcut: IPv4 or hostname with optional :port only; add bracketed IPv6 if someone needs it.
var hostRe = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)

// validHost checks HDHR_IP, which ends up inside URLs handed to ffmpeg.
func validHost(h string) error {
	if h == "" {
		return errors.New("not set; give the tuner's IP address, e.g. HDHR_IP=192.0.2.10")
	}
	if !hostRe.MatchString(h) {
		return fmt.Errorf("%q is not an IP address or host name", h)
	}
	return nil
}

// checkWritable logs, but does not stop the app, when the HLS folder is unusable.
func checkWritable(dir string) {
	err := os.MkdirAll(dir, 0o700)
	if err == nil {
		var f *os.File
		if f, err = os.CreateTemp(dir, ".probe"); err == nil {
			f.Close()
			os.Remove(filepath.Clean(f.Name()))
		}
	}
	if err != nil {
		log.Printf("WARNING: %s is not writable by uid %d gid %d (%v). Channel list and tuner status still work; playback will fail until this is fixed.",
			dir, os.Getuid(), os.Getgid(), err)
	}
}
