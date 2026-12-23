package main

import (
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFFmpegArgs(t *testing.T) {
	join := func(o encodeOpts) string { return strings.Join(ffmpegArgs("SRC", o, "/d"), " ") }
	if a := join(encodeOpts{Quality: "antenna"}); !strings.Contains(a, "-c copy -f mpegts") || strings.Contains(a, "libx264") {
		t.Errorf("antenna mode must not encode: %s", a)
	}
	a := join(encodeOpts{Quality: "mobile", Audio: 2})
	for _, want := range []string{"-map 0:a:2?", "scale=-2:720", "libx264", "-hls_time 1", "force_key_frames"} {
		if !strings.Contains(a, want) {
			t.Errorf("mobile args lack %q: %s", want, a)
		}
	}
	if a := join(encodeOpts{Quality: "audio", Audio: 1, HW: true}); !strings.Contains(a, "-map 0:a:1? -vn") || strings.Contains(a, "libx264") || strings.Contains(a, "vaapi") {
		t.Errorf("audio mode must carry sound only: %s", a)
	}
	if a := join(encodeOpts{Quality: "high", HW: true}); !strings.Contains(a, "h264_vaapi") || strings.Contains(a, "libx264") {
		t.Errorf("hardware args wrong: %s", a)
	}
}

func TestScanFFmpegAudioTracks(t *testing.T) {
	log := `[info] Input #0, mpegts, from 'http://x':
[info]   Stream #0:0[0x31]: Video: mpeg2video (Main)
[info]   Stream #0:1[0x34](eng): Audio: ac3, 48000 Hz, 5.1(side), fltp, 384 kb/s
[info]   Stream #0:2[0x35](spa): Audio: ac3, 48000 Hz, stereo, fltp, 192 kb/s
[info]   Stream #0:3[0x36](eng): Audio: ac3, 48000 Hz, mono, fltp, 96 kb/s (visual impaired)
[info] Output #0, hls, to '/d/index.m3u8':
[info]   Stream #0:1: Audio: aac
`
	var got []audioTrack
	scanFFmpeg(strings.NewReader(log), "test", func(tr []audioTrack, _ []string) { got = tr })
	want := []string{"English", "Spanish", "English (described video)"}
	if len(got) != 3 {
		t.Fatalf("tracks = %+v", got)
	}
	for i, w := range want {
		if got[i].Label != w || got[i].Index != i {
			t.Errorf("track %d = %+v, want %s", i, got[i], w)
		}
	}
}

// A weak signal repeats the same few errors all the time; the log gets each kind once a minute.
func TestScanFFmpegRepeats(t *testing.T) {
	var out strings.Builder
	log.SetOutput(&out)
	scanFFmpeg(strings.NewReader(`[mpeg2video @ 0x55f7] [error] Invalid frame dimensions 0x0.
[mpeg2video @ 0x61a0] [error] Invalid frame dimensions 0x0.
[hls @ 0x55f7] [warning] Non-monotonic DTS; previous: 12, current: 5
[hls @ 0x55f7] [warning] Non-monotonic DTS; previous: 990504, current: 989459
`), "repeats", nil)
	log.SetOutput(os.Stderr)
	if n := strings.Count(out.String(), "repeats ["); n != 2 {
		t.Errorf("%d lines logged, want one of each kind:\n%s", n, out.String())
	}
}

func TestGuideNowAndNext(t *testing.T) {
	now := time.Now().Unix()
	var gotAuth string
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.URL.Query().Get("DeviceAuth")
		w.Write([]byte(`[{"GuideNumber":"5.1","Guide":[
			{"StartTime":` + itoa(now-7200) + `,"EndTime":` + itoa(now-3600) + `,"Title":"Over"},
			{"StartTime":` + itoa(now-600) + `,"EndTime":` + itoa(now+600) + `,"Title":"Now"},
			{"StartTime":` + itoa(now+600) + `,"EndTime":` + itoa(now+1800) + `,"Title":"Next"},
			{"StartTime":` + itoa(now+1800) + `,"EndTime":` + itoa(now+3600) + `,"Title":"Later"},
			{"StartTime":` + itoa(now+5*3600) + `,"EndTime":` + itoa(now+6*3600) + `,"Title":"Too far"}]}]`))
	}))
	defer svc.Close()
	host := fakeTunerServer(t, `[]`)
	g := &guide{dev: newDevice(host), url: svc.URL}
	got := g.get()["5.1"]
	if len(got) != 3 || got[0].Title != "Now" || got[1].Title != "Next" || got[2].Title != "Later" {
		t.Errorf("guide = %+v", got)
	}
	if gotAuth != "secret-auth" {
		t.Errorf("DeviceAuth sent = %q", gotAuth)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestLoginLockoutAndPersistence(t *testing.T) {
	dir := ramDir(t)
	a := newAuth("viewer", "secret", os.DirFS("web"), openStore(dir))
	h := a.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("in")) }))
	post := func(pass string) *httptest.ResponseRecorder {
		form := url.Values{"username": {"viewer"}, "password": {pass}}
		r := httptest.NewRequest("POST", "/login", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := post("secret"); len(rec.Result().Cookies()) != 1 {
		t.Fatal("no cookie")
	} else {
		// A fresh process reading the same /config must accept the cookie.
		b := newAuth("viewer", "secret", os.DirFS("web"), openStore(dir))
		r := httptest.NewRequest("GET", "/api/x", nil)
		r.AddCookie(rec.Result().Cookies()[0])
		if !b.valid(r) {
			t.Error("sign-in lost after restart")
		}
	}
	for i := 0; i < maxFailures; i++ {
		a.fail("192.0.2.1") // same address httptest uses
	}
	if loc := post("secret").Header().Get("Location"); loc != "/login?locked=1" {
		t.Errorf("locked address got %q", loc)
	}
}

func TestTunerUsageLabels(t *testing.T) {
	m := newManager(ramDir(t), newDevice("127.0.0.1"), time.Minute)
	m.hub.connect = fakeStream(new(atomic.Int32))
	mine := &session{id: strings.Repeat("a", 32), channel: "5.1", started: time.Now(), done: make(chan struct{})}
	theirs := &session{id: strings.Repeat("b", 32), channel: "11.1", started: time.Now(), done: make(chan struct{})}
	m.sessions[mine.id], m.sessions[theirs.id] = mine, theirs
	for _, ch := range []string{"5.1", "11.1"} {
		tp, err := m.hub.open(context.Background(), ch, "viewer")
		if err != nil {
			t.Fatal(err)
		}
		defer tp.Close()
	}
	rep := tunerReport{Tuners: []tunerStatus{
		{Resource: "tuner0", Channel: "5.1", busy: true},
		{Resource: "tuner1", Channel: "11.1", busy: true},
		{Resource: "tuner2", Channel: "9.1", busy: true},
		{Resource: "tuner3"},
	}}
	m.label(&rep, mine.id, nil)
	want := []string{"me", "signalhop", "other", ""}
	for i, w := range want {
		if rep.Tuners[i].User != w {
			t.Errorf("tuner %d user = %q, want %q", i, rep.Tuners[i].User, w)
		}
	}
	if rep.Tuners[1].Stream == "" || rep.Tuners[2].Stream != "" {
		t.Errorf("stream tags = %q, %q", rep.Tuners[1].Stream, rep.Tuners[2].Stream)
	}
	if strings.Contains(rep.Tuners[1].Stream, theirs.id[:8]) {
		t.Error("tag leaks the session id")
	}
	rep.Tuners[2].User = ""
	m.label(&rep, mine.id, []string{"9.1"})
	if rep.Tuners[2].User != "other" {
		t.Errorf("a tuner SignalHop doesn't hold = %q", rep.Tuners[2].User)
	}
	if m.hub.stopTag("nope") {
		t.Error("unknown tag stopped something")
	}
	if !m.hub.stopTag(rep.Tuners[1].Stream) || len(m.hub.snapshot()) != 1 {
		t.Error("stopping a tuner by its tag")
	}
}

// A paused viewer's keep-alive holds the stream for minutes, and a later playlist
// fetch must not shorten that hold.
func TestPausedHold(t *testing.T) {
	m := newManager(ramDir(t), &device{}, 15*time.Second)
	s := &session{id: "abc"}
	m.sessions["abc"] = s
	m.hold("abc")
	s.touch()
	left := time.Until(time.Unix(0, s.lastHit.Load()))
	if left < pausedHold-time.Second {
		t.Errorf("hold shortened to %v", left)
	}
}

// The version is for signed-in viewers only; the health check reveals nothing.
func TestVersionNeedsSignIn(t *testing.T) {
	if public("/api/version") || !public("/healthz") {
		t.Error("only /healthz may skip sign-in")
	}
}
