package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCleanupPlan(t *testing.T) {
	now := time.Now()
	day := int64(24 * 3600)
	db := &dvrDB{Settings: dvrSettings{LowSpaceGB: 10}, Rules: []*rule{{ID: "r", Kind: "series", Keep: 2}}}
	add := func(id, ruleID string, start, watched int64, status string) {
		db.Jobs = append(db.Jobs, &job{ID: id, Rule: ruleID, Start: start, Status: status, Watched: watched, Size: 4 << 30})
	}
	add("s1", "r", 1, 0, "done")
	add("s2", "r", 2, 0, "done")
	add("s3", "r", 3, 0, "done")
	add("s4", "r", 4, 0, "processing") // never touched while converting
	add("old", "", 0, now.Unix()-40*day, "done")
	add("new", "", 5, now.Unix()-day, "done")

	got := cleanupPlan(db, 100<<30, now)
	if len(got) != 1 || got["s1"] == "" {
		t.Fatalf("keep newest 2: got %v, want only s1", got)
	}
	db.Settings.CleanWatched = true
	if got = cleanupPlan(db, 100<<30, now); got["old"] == "" || got["new"] != "" {
		t.Errorf("watched 40 days ago should go, watched yesterday stay: %v", got)
	}
	// 3 GB free, low below 10: s1 and old free 8 GB (11 GB), so nothing more goes.
	db.Settings.CleanLow = true
	if got = cleanupPlan(db, 3<<30, now); len(got) != 2 {
		t.Errorf("low space: got %v, want s1 and old only", got)
	}
	// 0 free: needs 10 GB; s1+old give 8, the oldest left (s2) gives 4 more.
	if got = cleanupPlan(db, 0, now); len(got) != 3 || got["s2"] == "" || got["s4"] != "" {
		t.Errorf("low space: got %v, want s1, old and s2", got)
	}
}

func TestEditRuleReplans(t *testing.T) {
	root := ramDir(t)
	dev := fakeTuner(t, `[{"GuideNumber":"5.1","GuideName":"Five"},{"GuideNumber":"7.1","GuideName":"Seven"}]`)
	d := openDVR(root, dev, newManager(root, dev, time.Minute), &guide{dev: dev})
	start := time.Now().Add(24 * time.Hour).Unix()
	planned := func(channel string, minutes int64) { // at once, for the answer to the page
		t.Helper()
		if jobs := d.view().Jobs; len(jobs) != 1 || jobs[0].Status != "scheduled" || jobs[0].Channel != channel || jobs[0].End != start+minutes*60 {
			t.Errorf("planned = %+v, want one show on %s", jobs, channel)
		}
	}
	if err := d.addRule(rule{Kind: "time", Channel: "5.1", Start: start, Minutes: 30, Repeat: "once", Title: "Show"}); err != nil {
		t.Fatal(err)
	}
	planned("5.1", 30)
	var id string
	d.store.read(func(db *dvrDB) { id = db.Rules[0].ID })
	five := 5
	if err := d.editRule(id, rule{Kind: "series", Channel: "7.1", Start: start, Minutes: 45, Repeat: "weekly", Title: "Show 2", After: &five}); err != nil {
		t.Fatal(err)
	}
	planned("7.1", 45)
	d.store.read(func(db *dvrDB) {
		r := db.Rules[0]
		if len(db.Rules) != 1 || r.ID != id || r.Kind != "time" || r.Channel != "7.1" || r.Minutes != 45 || *r.After != 5 {
			t.Errorf("rule after edit = %+v", r)
		}
	})
	if err := d.editRule("nope", rule{}); err == nil {
		t.Error("editing a missing rule should fail")
	}
	if err := d.editRule(id, rule{Channel: "9.9", Minutes: 30, Repeat: "once", Start: start}); err == nil {
		t.Error("an unknown channel should be refused")
	}
}

func TestLibraryRefreshAndAlerts(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path+" "+r.Header.Get("X-Plex-Token")+r.Header.Get("X-Emby-Token")+r.Header.Get("Title")+" "+string(body))
		mu.Unlock()
		if r.Header.Get("X-Plex-Token")+r.Header.Get("X-Emby-Token") == "bad" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/library/sections":
			w.Write([]byte(`{"MediaContainer":{"Directory":[{"Key":"1"},{"Key":"2"},{"Key":"../x"}]}}`))
		case "/Library/VirtualFolders":
			w.Write([]byte(`[{},{}]`))
		}
	}))
	defer srv.Close()
	o := newOutside(&store{})
	ctx := context.Background()

	o.st.update(func(s *settings) { s.Library = libraryConf{Kind: "plex", URL: srv.URL, Key: "tok"} })
	if n, err := o.refreshLibrary(ctx, true); err != nil || n != 3 {
		t.Fatalf("plex: %d, %v", n, err)
	}
	o.st.update(func(s *settings) { s.Library = libraryConf{Kind: "jellyfin", URL: srv.URL, Key: "jf"} })
	if n, err := o.refreshLibrary(ctx, true); err != nil || n != 2 {
		t.Fatalf("jellyfin: %d, %v", n, err)
	}
	o.st.update(func(s *settings) { s.Library.Key = "bad" })
	if _, err := o.refreshLibrary(ctx, false); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("a refused key should say so, got %v", err)
	}
	o.st.update(func(s *settings) { s.Alerts = alertConf{URL: srv.URL + "/topic", Failed: true} })
	o.send(ctx, alertSaved, "recording saved", "x", false) // switched off: not sent
	if err := o.send(ctx, alertFailed, "recording failed", "News (5.1)", false); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /library/sections tok ", "GET /library/sections/1/refresh tok ", "GET /library/sections/2/refresh tok ",
		"GET /Library/VirtualFolders jf ", "POST /Library/Refresh jf ", "GET /Library/VirtualFolders bad ",
		"POST /topic SignalHop: recording failed News (5.1)",
	}
	if strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	if v := o.view(); v.HasKey != true || v.Alerts.URL != "" || strings.Contains(v.LibURL+v.AlertHost, "bad") {
		t.Errorf("the page view leaks a key or address: %+v", v)
	}
}

func TestOutsideInputChecks(t *testing.T) {
	for _, s := range []string{"", "ftp://x", "plex.local", "http://", "http://a b", "javascript:alert(1)"} {
		if _, err := checkAddress(s); err == nil {
			t.Errorf("address %q accepted", s)
		}
	}
	if a, err := checkAddress(" http://nas.local:32400/ "); err != nil || a != "http://nas.local:32400" {
		t.Errorf("good address: %q, %v", a, err)
	}
	for _, k := range []string{"a b", "x\r\nHost: evil", "é"} {
		if checkKey(k) == nil {
			t.Errorf("key %q accepted", k)
		}
	}
}

func TestCleanupDeletesFiles(t *testing.T) {
	root := ramDir(t)
	dev := &device{}
	d := openDVR(root, dev, newManager(root, dev, time.Minute), &guide{dev: dev})
	for _, f := range []string{"Show/a.mkv", "Show/a.en.srt", "Show/b.mkv"} {
		os.MkdirAll(filepath.Join(root, "Show"), 0o700)
		os.WriteFile(filepath.Join(root, f), []byte("x"), 0o600)
	}
	d.store.update(func(db *dvrDB) {
		db.Rules = []*rule{{ID: "r", Kind: "series", Keep: 1}}
		db.Jobs = []*job{
			{ID: "a", Rule: "r", Start: 1, Status: "done", File: "Show/a.mkv", Size: 1},
			{ID: "b", Rule: "r", Start: 2, Status: "done", File: "Show/b.mkv", Size: 1},
		}
	})
	d.cleanup(time.Now())
	for f, want := range map[string]bool{"Show/a.mkv": false, "Show/a.en.srt": false, "Show/b.mkv": true} {
		if _, err := os.Stat(filepath.Join(root, f)); (err == nil) != want {
			t.Errorf("%s exists = %v, want %v", f, err == nil, want)
		}
	}
	d.store.read(func(db *dvrDB) {
		if a := db.job("a"); a.Status != "cleaned" || a.File != "" || !strings.Contains(a.Error, "newest 1") {
			t.Errorf("cleaned entry = %+v", a)
		}
	})
}
