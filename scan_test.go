package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChannelScan(t *testing.T) {
	var got string
	tuner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lineup.post":
			got = r.Method + " " + r.URL.RawQuery
		case "/lineup_status.json":
			w.Write([]byte(`{"ScanInProgress":1,"Progress":45,"Found":23}`))
		}
	}))
	defer tuner.Close()
	dev := newDevice(strings.TrimPrefix(tuner.URL, "http://"))
	mux := http.NewServeMux()
	registerScan(mux, dev, newManager(ramDir(t), dev, time.Minute), nil)
	call := func(method, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, "/api/tuner/scan", strings.NewReader(body)))
		return w
	}
	if w := call("POST", `{"source":"Satellite; reboot"}`); w.Code != 400 {
		t.Fatalf("bad source: %d", w.Code)
	}
	if w := call("POST", `{"source":"Antenna"}`); w.Code != 200 || got != "POST scan=start&source=Antenna" {
		t.Fatalf("start: %d %q", w.Code, got)
	}
	if w := call("GET", ""); !strings.Contains(w.Body.String(), `"progress":45`) || !strings.Contains(w.Body.String(), `"found":23`) {
		t.Fatalf("status: %s", w.Body.String())
	}
}
