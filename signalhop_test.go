package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// ramDir gives a test its own folder in memory (/dev/shm), so tests never write to a real disk.
// shortcut: falls back to the OS temp folder where /dev/shm is missing (non-Linux); fine for development.
func ramDir(t *testing.T) string {
	t.Helper()
	if fi, err := os.Stat("/dev/shm"); err != nil || !fi.IsDir() {
		return t.TempDir()
	}
	d, err := os.MkdirTemp("/dev/shm", "signalhop-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

// newDevice makes a device already pointed at host.
func newDevice(host string) *device {
	d := &device{client: &http.Client{Timeout: 5 * time.Second}}
	d.use(&tunerInfo{Host: host})
	return d
}

// fakeTunerServer stands in for the HDHomeRun web API on loopback; returns its host:port.
func fakeTunerServer(t *testing.T, lineup string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/discover.json":
			w.Write([]byte(`{"FriendlyName":"HDHomeRun DUO","ModelNumber":"HDHR5-2US","DeviceID":"1234ABCD","DeviceAuth":"secret-auth","TunerCount":2}`))
		case "/lineup.json":
			w.Write([]byte(lineup))
		case "/status.json":
			w.Write([]byte(`[{"Resource":"tuner0","VctNumber":"5.1","TargetIP":"192.0.2.2","SignalStrengthPercent":100,"SignalQualityPercent":66,"SymbolQualityPercent":100},{"Resource":"tuner1"},{"Resource":"network"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://")
}

func fakeTuner(t *testing.T, lineup string) *device { return newDevice(fakeTunerServer(t, lineup)) }

func TestLineupAndStatus(t *testing.T) {
	d := fakeTuner(t, `[{"GuideNumber":"5.1","GuideName":"KTV"},{"GuideNumber":"7.1","GuideName":"News"}]`)
	list, err := d.channels(false)
	if err != nil || len(list) != 2 || list[1].GuideName != "News" {
		t.Fatalf("channels = %v, %v", list, err)
	}
	if !d.hasChannel("5.1") || d.hasChannel("9.9") {
		t.Error("hasChannel wrong")
	}
	rep, err := d.status()
	if err != nil || rep.InUse != 1 || rep.Total != 2 || rep.Tuners[0].Channel != "5.1" || rep.Tuners[0].Quality != 66 {
		t.Errorf("status = %+v, %v", rep, err)
	}
	if got := d.streamURL("5.1"); !strings.HasPrefix(got, "http://127.0.0.1:5004/auto/v5.1") {
		t.Errorf("streamURL = %s", got)
	}
}

func TestEmptyRefreshKeepsOldList(t *testing.T) {
	d := fakeTuner(t, `[]`)
	d.lineup = []Channel{{"2.1", "Old"}}
	list, err := d.channels(true)
	if err == nil || len(list) != 1 {
		t.Fatalf("want old list kept and an error, got %v, %v", list, err)
	}
}

func TestValidHost(t *testing.T) {
	for _, ok := range []string{"192.0.2.10", "tuner.home", "127.0.0.1:8099"} {
		if validHost(ok) != nil {
			t.Errorf("%q rejected", ok)
		}
	}
	for _, bad := range []string{"", "1.2.3.4/x", "a b", "x;rm -rf /", "host:99999999"} {
		if validHost(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// fakeFFmpeg writes a playlist and then idles like a live encode.
func fakeFFmpeg(ctx context.Context, _ string, _ encodeOpts, dir string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", `echo '#EXTM3U' > "$1/index.m3u8"; exec sleep 30`, "sh", dir)
}

func TestSessionLifecycle(t *testing.T) {
	m := newManager(ramDir(t), newDevice("127.0.0.1"), 300*time.Millisecond)
	m.command = fakeFFmpeg
	m.hub.connect = fakeStream(new(atomic.Int32))
	s, err := m.start(t.Context(), "5.1", encodeOpts{Quality: "high"})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.waitReady(t.Context(), s, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if !m.touch(s.id) {
		t.Fatal("session missing after start")
	}
	time.Sleep(400 * time.Millisecond)
	m.reapIdle()
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
		t.Fatal("idle session was not stopped")
	}
	if _, err := os.Stat(s.dir); !os.IsNotExist(err) {
		t.Error("session folder not removed")
	}
	if m.touch(s.id) {
		t.Error("stopped session still listed")
	}
}

func TestFailedTuneReportsError(t *testing.T) {
	m := newManager(ramDir(t), newDevice("127.0.0.1"), time.Minute)
	m.command = func(ctx context.Context, _ string, _ encodeOpts, _ string) *exec.Cmd {
		return exec.CommandContext(ctx, "false")
	}
	m.hub.connect = fakeStream(new(atomic.Int32))
	s, err := m.start(t.Context(), "5.1", encodeOpts{Quality: "mobile"})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.waitReady(t.Context(), s, 5*time.Second); err == nil || !strings.Contains(err.Error(), "tuners") {
		t.Errorf("want tuner error, got %v", err)
	}
}

func TestHLSPathsAreChecked(t *testing.T) {
	m := newManager(ramDir(t), newDevice("127.0.0.1"), time.Minute)
	mux := http.NewServeMux()
	registerAPI(mux, m.dev, m, &encoder{store: openStore(ramDir(t))}, nil)
	for _, p := range []string{"/hls/0123456789abcdef0123456789abcdef/live.m3u8", "/hls/xyz/live.m3u8", "/hls/0123456789abcdef0123456789abcdef/..%2f..%2fetc"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: code %d, want 404", p, rec.Code)
		}
	}
}

func TestAuthGate(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("in")) })
	a := newAuth("viewer", "secret", os.DirFS("web"), openStore(ramDir(t)))
	h := a.wrap(ok)
	get := func(path string, c *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if c != nil {
			r.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if get("/healthz", nil).Code != 200 {
		t.Error("healthz must be public")
	}
	if get("/api/status", nil).Code != 401 {
		t.Error("api must need sign-in")
	}
	if get("/", nil).Code != http.StatusSeeOther {
		t.Error("page must redirect to /login")
	}

	form := url.Values{"username": {"viewer"}, "password": {"secret"}}
	r := httptest.NewRequest("POST", "/login", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("no session cookie after sign-in")
	}
	if got := get("/api/status", cookies[0]); got.Code != 200 {
		t.Errorf("signed-in request got %d", got.Code)
	}
	if newAuth("", "", nil, nil).enabled() {
		t.Error("auth must be off without env vars")
	}
}
