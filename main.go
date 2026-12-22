// SignalHop: a browser live-TV player for an HDHomeRun tuner.
package main

import (
	"strconv"
	_ "time/tzdata" // TZ works without the OS's time zone files: dates in recording names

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

// version is set by the image build from the release tag (-ldflags "-X main.version=1.5.1").
var version = "dev"

const idleTimeout = 15 * time.Second

func main() {
	fixed := os.Getenv("HDHR_IP") // optional: skips discovery
	if fixed != "" {
		if err := validHost(fixed); err != nil {
			log.Fatalf("HDHR_IP: %v", err)
		}
	}
	port := envOr("PORT", "8080")
	hlsDir := envOr("HLS_DIR", "/tmp/hls")
	if err := writable(hlsDir); err != nil {
		log.Printf("WARNING: %s is not writable by uid %d gid %d (%v). Channel list and tuner status still work; playback will fail until this is fixed.",
			hlsDir, os.Getuid(), os.Getgid(), err)
	}
	st := openStore(envOr("CONFIG_DIR", "/config"))

	dev := &device{client: &http.Client{Timeout: 5 * time.Second}}
	streams := newManager(hlsDir, dev, idleTimeout)
	liveBreaks = newBreakWatch(streams.hub)
	tuner := &tunerControl{dev: dev, streams: streams, store: st, fixed: fixed, cloudURL: cloudDiscoverURL}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go streams.reapLoop(ctx, 3*time.Second)
	go tuner.startup(ctx)
	go checkUpdates(ctx, releasesURL)
	g := &guide{dev: dev, url: guideURL}
	out := newOutside(st)
	recDir := envOr("RECORDINGS_DIR", st.get().RecordingsDir)
	if recDir == "" {
		recDir = "/recordings"
	}
	folderSkip = []string{filepath.Clean(envOr("CONFIG_DIR", "/config")), filepath.Clean(hlsDir), filepath.Clean(recDir)}
	rec := openDVR(recDir, dev, streams, g)

	if tp := os.Getenv("TUNER_PORT"); tp != "" { // opt-in: SignalHop as a network tuner for Plex and others
		if n, err := strconv.Atoi(tp); err != nil || n < 1 || n > 65535 || tp == port {
			log.Fatalf("TUNER_PORT must be a free port number other than PORT, not %q", tp)
		}
		go servePlexTuner(ctx, tp, dev, streams.hub)
	}

	web, _ := fs.Sub(webFS, "web")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, _ *http.Request) { // behind sign-in, unlike /healthz
		writeJSON(w, http.StatusOK, map[string]any{"version": version, "newer": newerVersion.Load()})
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "ok") })
	enc := &encoder{store: st}
	go enc.detect()
	registerAPI(mux, dev, streams, enc, rec)
	registerWarm(mux, dev, streams, enc, rec, st)
	registerDVR(mux, rec)
	if rec == nil {
		registerFolderChoice(mux, st, streams)
	}
	registerOutside(mux, out)
	brain := newAI(st, g)
	registerAI(mux, brain, rec)
	registerLiveCaptions(mux, brain, streams)
	if rec != nil {
		rec.out, rec.capQ = out, make(chan string, 200)
		rec.resumeCaptions()
		go rec.loop(ctx)
		go rec.worker(ctx)
		go rec.captionWorker(ctx)
		go rec.detectAV1()
	}
	registerIPTV(mux, st, dev, g, streams.hub)
	registerUsage(mux, streams)
	registerScan(mux, dev, streams, rec)
	registerDisplay(mux, st)
	registerReminders(mux, st, g)
	registerLock(mux, st)
	registerProfiles(mux, st, rec)
	registerSignalHistory(mux, envOr("CONFIG_DIR", "/config"))
	registerFree(mux, streams, rec)
	tuner.register(mux)
	enc.register(mux)
	g.register(mux)
	g.registerSearch(mux)
	if err := registerPage(mux, web); err != nil {
		log.Fatalf("the page could not be put together: %v", err)
	}
	mux.Handle("GET /", http.FileServerFS(web))
	mux.HandleFunc("GET /tv", func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, web, "tv.html") }) // TV remote mode
	mux.HandleFunc("GET /tv-setup.sh", serveTVSetup)                                                                   // LG TV setup over SSH (tvsetup.go)

	gate := newAuth(os.Getenv("SIGNALHOP_USERNAME"), os.Getenv("SIGNALHOP_PASSWORD"), web, st)
	srv := &http.Server{Addr: ":" + port, Handler: ownPages(gate.wrap(mux)), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		streams.stopAll() // frees the tuners before exit
		shut, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shut)
	}()
	log.Printf("SignalHop %s listening on :%s", version, port)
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
		return errors.New("empty address")
	}
	if !hostRe.MatchString(h) {
		return fmt.Errorf("%q is not an IP address or host name", h)
	}
	return nil
}

// writable creates dir if needed and proves a file can be written there.
func writable(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".probe")
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(filepath.Clean(f.Name()))
}
