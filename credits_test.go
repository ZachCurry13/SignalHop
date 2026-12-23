package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestShowAndMovieCast(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/singlesearch/shows") && r.URL.Query().Get("q") == "Nothing":
			http.NotFound(w, r)
		case strings.HasPrefix(r.URL.Path, "/singlesearch/shows"):
			w.Write([]byte(`{"id":7,"name":"Test Show","url":"https://example.com/s","_embedded":{"cast":[{"person":{"id":1,"name":"Lead Actor","image":{"medium":"https://example.com/1.jpg"}},"character":{"name":"Hero"}}]}}`))
		case r.URL.Path == "/shows/7/episodebynumber":
			if r.URL.Query().Get("season") != "2" || r.URL.Query().Get("number") != "5" {
				t.Errorf("episode asked as %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"id":99}`))
		case r.URL.Path == "/episodes/99/guestcast":
			w.Write([]byte(`[{"person":{"id":2,"name":"Guest Star"},"character":{"name":"Villain"}}]`))
		case r.URL.Path == "/w/api.php":
			w.Write([]byte(`{"search":[{"id":"Q1","label":"Test Movie","description":"1960 film by someone"},{"id":"Q2","label":"Test Movie","description":"1994 film by someone else"},{"id":"Q3","label":"Test Movie","description":"1994 novel"},
				{"id":"Q4","label":"Remade Movie","description":"2003 film by someone"},{"id":"Q2","label":"Remade Movie","description":"1950 film by someone else"}]}`))
		case r.URL.Path == "/sparql":
			if !strings.Contains(r.URL.Query().Get("query"), "wd:Q2 ") {
				t.Errorf("wrong film asked: %s", r.URL.Query().Get("query"))
			}
			w.Write([]byte(`{"results":{"bindings":[{"actor":{"value":"http://www.wikidata.org/entity/Q10"},"actorLabel":{"value":"Film Actor"},"charLabel":{"value":"Pilot"},"img":{"value":"http://commons.example/x.jpg"}}]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	oldT, oldA, oldS := tvmazeBase, wikidataAPI, wikidataSPQL
	tvmazeBase, wikidataAPI, wikidataSPQL = srv.URL, srv.URL+"/w/api.php", srv.URL+"/sparql"
	defer func() { tvmazeBase, wikidataAPI, wikidataSPQL = oldT, oldA, oldS }()

	c, err := showCast(context.Background(), show{Title: "Test Show", EpisodeNumber: "S02E05"})
	if err != nil || len(c.Cast) != 2 || !c.Cast[0].Guest || c.Cast[0].Name != "Guest Star" || c.Cast[1].Role != "Hero" || c.Cast[1].ID != "1" {
		t.Fatalf("show cast = %+v, %v", c, err)
	}
	air := time.Date(1995, 6, 1, 0, 0, 0, 0, time.UTC).Unix()
	m, err := movieCast(context.Background(), show{Title: "Test Movie", Airdate: air, Filter: []string{"Movies"}})
	if err != nil || len(m.Cast) != 1 || m.Cast[0].ID != "Q10" || !strings.HasPrefix(m.Cast[0].Image, "https://") {
		t.Fatalf("movie cast = %+v, %v", m, err)
	}
	if _, err := movieCast(context.Background(), show{Title: "Remade Movie", Filter: []string{"Movies"}}); err != nil { // no date: the 1950 one
		t.Fatal(err)
	}
	if _, err := showCast(context.Background(), show{Title: "Nothing"}); err == nil {
		t.Fatal("a show with no cast should say so")
	}
}

func TestCastIDsAreChecked(t *testing.T) {
	for _, bad := range []string{"1; rm", "../x", "Q1 }", ""} {
		if tvmazeID.MatchString(bad) || qID.MatchString(bad) {
			t.Errorf("%q passed", bad)
		}
	}
}
