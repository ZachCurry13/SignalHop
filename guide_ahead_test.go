package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// The guide service sends about four hours at a time: together the pages must leave no hole.
func TestTwoDayGuideHasNoHoles(t *testing.T) {
	now := time.Now().Unix()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		from, _ := strconv.ParseInt(r.URL.Query().Get("Start"), 10, 64)
		from = max(from, now)
		var list []map[string]any
		for at := now - 900; at < from+4*3600; at += 1800 {
			if at+1800 > from {
				list = append(list, map[string]any{"StartTime": at, "EndTime": at + 1800, "Title": fmt.Sprint("Show ", at), "Filter": []string{"Movies"}})
			}
		}
		json.NewEncoder(w).Encode([]map[string]any{{"GuideNumber": "5.1", "Guide": list}})
	}))
	defer srv.Close()
	g := &guide{dev: fakeTuner(t, `[]`), url: srv.URL}
	mux := http.NewServeMux()
	g.register(mux)
	g.registerSearch(mux)
	api := httptest.NewServer(mux) // a real request, so the answer comes compressed as for a browser
	defer api.Close()

	resp, err := http.Get(api.URL + "/api/guide/ahead")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var ahead map[string][]program
	if err := json.NewDecoder(resp.Body).Decode(&ahead); err != nil || !resp.Uncompressed {
		t.Fatalf("the guide's answer: %v, compressed %v", err, resp.Uncompressed)
	}
	list := ahead["5.1"]
	if len(list) == 0 || list[len(list)-1].End < now+47*3600 {
		t.Fatalf("%d shows, not two days", len(list))
	}
	for i := 1; i < len(list); i++ {
		if list[i].Start != list[i-1].End {
			t.Fatalf("nothing between %d and %d minutes from now", (list[i-1].End-now)/60, (list[i].Start-now)/60)
		}
	}
	if n := len(byKind(g.long, "Movies", time.Now())); n != len(list) {
		t.Errorf("%d movies listed of %d", n, len(list))
	}
	if n := len(searchGuide(g.long, "show", time.Now())); n != 40 {
		t.Errorf("a search by name lists %d", n)
	}
}
