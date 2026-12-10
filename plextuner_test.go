package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPlexTuner(t *testing.T) {
	dev := fakeTuner(t, `[{"GuideNumber":"6.4","GuideName":"Six"}]`)
	dev.use(&tunerInfo{Host: fakeTunerServer(t, `[{"GuideNumber":"6.4","GuideName":"Six"}]`), Tuners: 4})
	var conns atomic.Int32
	h := newHub(dev)
	h.connect = fakeStream(&conns)
	srv := httptest.NewServer(plexTunerMux(dev, h))
	defer srv.Close()

	var disc map[string]any
	r, _ := http.Get(srv.URL + "/discover.json")
	json.NewDecoder(r.Body).Decode(&disc)
	r.Body.Close()
	if disc["TunerCount"] != 4.0 || !strings.HasSuffix(disc["LineupURL"].(string), "/lineup.json") {
		t.Errorf("discover = %v", disc)
	}
	var lineup []map[string]string
	r, _ = http.Get(srv.URL + "/lineup.json")
	json.NewDecoder(r.Body).Decode(&lineup)
	r.Body.Close()
	if len(lineup) != 1 || !strings.HasSuffix(lineup[0]["URL"], "/auto/v6.4") {
		t.Fatalf("lineup = %v", lineup)
	}
	// Two media-server streams of one channel share one tuner connection.
	a, _ := http.Get(lineup[0]["URL"])
	b, _ := http.Get(lineup[0]["URL"])
	buf := make([]byte, 5000)
	for _, resp := range []*http.Response{a, b} {
		if n, _ := io.ReadFull(resp.Body, buf); resp.StatusCode != 200 || n != len(buf) {
			t.Errorf("stream: %d, %d bytes", resp.StatusCode, n)
		}
	}
	a.Body.Close()
	b.Body.Close()
	if conns.Load() != 1 {
		t.Errorf("%d tuner connections for one channel", conns.Load())
	}
	for _, p := range []string{"/auto/v9.9", "/auto/x6.4", "/auto/v6.4;id"} {
		if r, _ := http.Get(srv.URL + p); r.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", p, r.StatusCode)
		}
	}
}
