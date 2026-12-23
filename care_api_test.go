package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// call sends one request to a handler and returns the status and the answer.
func call(h http.Handler, method, path, body string, hdr ...string) (int, string) {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

// Another website open in the browser cannot change anything here; our own pages and programs can.
func TestOwnPagesOnly(t *testing.T) {
	h := ownPages(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	for _, c := range []struct {
		method, header, value string
		want                  int
	}{
		{"POST", "Origin", "http://example.com", 200}, // httptest's own host
		{"POST", "Origin", "http://evil.test", 403},
		{"POST", "Sec-Fetch-Site", "cross-site", 403},
		{"POST", "Sec-Fetch-Site", "same-origin", 200},
		{"POST", "User-Agent", "curl", 200},
		{"GET", "Origin", "http://evil.test", 200}, // a cast TV fetching the video
	} {
		if got, _ := call(h, c.method, "/api/x", "", c.header, c.value); got != c.want {
			t.Errorf("%s with %s %s: %d, want %d", c.method, c.header, c.value, got, c.want)
		}
	}
}

func TestPeople(t *testing.T) {
	d, mux := testDVR(t), http.NewServeMux()
	registerProfiles(mux, openStore(ramDir(t)), d)
	for i := 0; i < 10; i++ {
		if code, b := call(mux, "POST", "/api/profiles", `{"name":"P`+string(rune('0'+i))+`"}`); code != 200 {
			t.Fatal(code, b)
		}
	}
	if code, b := call(mux, "POST", "/api/profiles", `{"name":"One more"}`); code != http.StatusConflict || !strings.Contains(b, "10 people") {
		t.Errorf("an 11th person: %d %s", code, b)
	}
	d.store.update(func(db *dvrDB) { db.Jobs = []*job{{ID: "a", Positions: map[string]float64{"P1": 60, "P2": 90}}} })
	call(mux, "POST", "/api/profiles", `{"name":"P1","remove":true}`)
	d.store.read(func(db *dvrDB) {
		if p := db.Jobs[0].Positions; len(p) != 1 || p["P2"] != 90 {
			t.Errorf("resume points after removing P1: %v", p)
		}
	})
}

// Signing in while other requests check their sign-in; run with -race.
func TestSettingsAreCopied(t *testing.T) {
	st := openStore(ramDir(t))
	st.update(func(s *settings) { s.Logins = map[string]int64{"a": 1} })
	done := make(chan bool)
	go func() {
		for i := 0; i < 200; i++ {
			st.update(func(s *settings) { s.Logins["b"] = int64(i) })
		}
		close(done)
	}()
	for i := 0; i < 200; i++ {
		_ = st.get().Logins["b"]
	}
	<-done
}

// A saved key never goes to an address it was not entered for.
func TestSavedKeyStaysWithItsServer(t *testing.T) {
	o, mux := newOutside(openStore(ramDir(t))), http.NewServeMux()
	registerOutside(mux, o)
	call(mux, "POST", "/api/outside/library", `{"kind":"plex","url":"http://nas:32400","key":"tok"}`)
	if code, _ := call(mux, "POST", "/api/outside/library", `{"kind":"plex","url":"http://other:32400"}`); code != 400 {
		t.Errorf("the key was kept for another address: %d", code)
	}
	if code, _ := call(mux, "POST", "/api/outside/library", `{"kind":"plex","url":"http://nas:32400"}`); code != 200 || o.st.get().Library.Key != "tok" {
		t.Errorf("a blank key should keep the saved one: %d, %q", code, o.st.get().Library.Key)
	}
}

// A clip counts as watched near its end, not after its first seconds, and cleanup leaves it alone.
func TestClipsWatchedAndKept(t *testing.T) {
	d, mux := testDVR(t), http.NewServeMux()
	registerDVR(mux, d)
	d.store.update(func(db *dvrDB) {
		db.Settings.CleanWatched, db.Settings.CleanLow, db.Settings.LowSpaceGB = true, true, 1<<20
		db.Jobs = []*job{{ID: "a", Status: "done", File: "Clips/a.mp4", Length: 60}, {ID: "b", Status: "done", File: "b.mkv", Length: 3600}}
	})
	watched := func(id string) (w int64) { d.store.read(func(db *dvrDB) { w = db.job(id).Watched }); return w }
	call(mux, "POST", "/api/dvr/jobs/a/position", `{"position":20}`)
	call(mux, "POST", "/api/dvr/jobs/b/position", `{"position":3500}`)
	if watched("a") != 0 || watched("b") == 0 {
		t.Errorf("20 of 60 s: %d; 3500 of 3600 s: %d", watched("a"), watched("b"))
	}
	if call(mux, "POST", "/api/dvr/jobs/a/position", `{"position":55}`); watched("a") == 0 {
		t.Error("55 of 60 s should count as watched")
	}
	d.store.read(func(db *dvrDB) {
		if plan := cleanupPlan(db, 0, time.Now().AddDate(0, 0, 60)); plan["a"] != "" || plan["b"] == "" {
			t.Errorf("cleanup picks %v", plan)
		}
	})
}

// Deleting the last recording or rule answers with empty lists, which the page can show; null broke it.
func TestErrorsAreSentences(t *testing.T) {
	for in, want := range map[string]string{"wrong PIN": "Wrong PIN", "SignalHop is": "SignalHop is", "50 at": "50 at", "“x”": "“x”", "": ""} {
		_, got := call(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { jsonError(w, http.StatusBadRequest, in) }), "GET", "/", "")
		if !strings.Contains(got, `"`+want+`"`) {
			t.Errorf("%q was sent as %s", in, got)
		}
	}
}

func TestEmptyLists(t *testing.T) {
	d, mux, off := testDVR(t), http.NewServeMux(), http.NewServeMux()
	registerDVR(mux, d)
	registerDVR(off, nil)
	for _, h := range []http.Handler{mux, off} {
		if _, b := call(h, "GET", "/api/dvr", ""); !strings.Contains(b, `"jobs":[]`) || !strings.Contains(b, `"rules":[]`) {
			t.Errorf("empty lists: %s", b)
		}
	}
}

// A recording of a locked channel is downloaded and cut only with the PIN.
func TestLockedDownload(t *testing.T) {
	d, mux := testDVR(t), http.NewServeMux()
	registerDownload(mux, d)
	registerClip(mux, d)
	defer func() { locks.st = nil }()
	locks.st = openStore(ramDir(t))
	locks.st.update(func(s *settings) { s.Lock = lockConf{Hash: pinHash("", "1234"), Channels: []string{"5.1"}} })
	id := "0123456789abcdef"
	write(t, filepath.Join(d.dir, "a.mkv"))
	d.store.update(func(db *dvrDB) { db.Jobs = []*job{{ID: id, Channel: "5.1", Status: "done", File: "a.mkv"}} })
	if code, _ := call(mux, "GET", "/api/dvr/jobs/"+id+"/download", ""); code != 403 {
		t.Errorf("download without a PIN: %d", code)
	}
	if code, _ := call(mux, "POST", "/api/dvr/jobs/"+id+"/ticket", `{"pin":"9999"}`); code != 403 {
		t.Errorf("ticket with a wrong PIN: %d", code)
	}
	if code, _ := call(mux, "POST", "/api/clip", `{"id":"`+id+`","from":0,"to":5}`); code != 403 {
		t.Errorf("clip without a PIN: %d", code)
	}
	_, b := call(mux, "POST", "/api/dvr/jobs/"+id+"/ticket", `{"pin":"1234"}`)
	ticket := strings.Split(b, `"`)[3]
	if code, b := call(mux, "GET", "/api/dvr/jobs/"+id+"/download?ticket="+ticket, ""); code != 200 || b != "x" {
		t.Errorf("download with a ticket: %d %q", code, b)
	}
}

// The guide outlives one failed refresh; a missed recording is told even before a tuner is found.
func TestGuideAndMissedAlert(t *testing.T) {
	now, up := time.Now().Unix(), true
	alerts := make(chan string, 5)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			alerts <- r.Header.Get("Title")
		} else if !up {
			w.WriteHeader(500)
		} else {
			w.Write([]byte(`[{"GuideNumber":"5.1","Guide":[{"StartTime":` + itoa(now-60) + `,"EndTime":` + itoa(now+600) + `,"Title":"News"}]}]`))
		}
	}))
	defer srv.Close()
	g := &guide{dev: fakeTuner(t, `[]`), url: srv.URL}
	if len(g.get()["5.1"]) != 1 {
		t.Fatal("no guide")
	}
	up, g.fetched = false, time.Time{}
	if len(g.get()["5.1"]) != 1 {
		t.Error("one failed refresh emptied the guide")
	}
	if wait := guideTTL - time.Since(g.fetched); wait > 2*time.Minute {
		t.Errorf("asked again in %v", wait)
	}
	if retryIn(1, longTTL) != 4*time.Minute || retryIn(9, longTTL) != longTTL || retryIn(500, longTTL) != longTTL {
		t.Error("waits after more failures")
	}

	root := ramDir(t)
	d := openDVR(root, &device{}, newManager(root, &device{}, time.Minute), &guide{dev: &device{}})
	d.out = newOutside(&store{cfg: settings{Alerts: alertConf{URL: srv.URL, Missed: true}}})
	d.store.update(func(db *dvrDB) {
		db.Jobs = []*job{{ID: "a", Title: "Show", Start: now - 900, End: now - 600, Status: "scheduled"}}
	})
	d.tick(time.Now())
	select {
	case <-alerts:
	case <-time.After(5 * time.Second):
		t.Error("nothing was said about the missed recording")
	}
}

func TestSameTitle(t *testing.T) {
	for a, b := range map[string]string{"Law & Order": "Law and Order", "Jeopardy!": "JEOPARDY", "9-1-1": "9-1-1"} {
		if !sameTitle(a, b) {
			t.Errorf("%q and %q are the same show", a, b)
		}
	}
	if sameTitle("Eyewitness News at Five", "10 News First") {
		t.Error("a local newscast matched another show")
	}
}
