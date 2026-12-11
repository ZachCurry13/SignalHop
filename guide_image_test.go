package main

import (
	"testing"
	"time"
)

func TestByKind(t *testing.T) {
	now := time.Unix(1000, 0)
	all := map[string][]program{"2.1": {
		{show: show{Title: "Game", Filter: []string{"Sports"}}, Start: 900, End: 2000},
		{show: show{Title: "Film", Filter: []string{"Movies"}}, Start: 2000, End: 3000},
		{show: show{Title: "Old game", Filter: []string{"Sports"}}, Start: 100, End: 500},
	}}
	got := byKind(all, "Sports", now)
	if len(got) != 1 || got[0].Title != "Game" {
		t.Fatalf("byKind: %+v", got)
	}
}

func TestGuideImage(t *testing.T) {
	for u, want := range map[string]bool{
		"https://img.hdhomerun.com/titles/C123.jpg":          true,
		"http://img.hdhomerun.com/titles/C123.jpg":           false,
		"https://img.hdhomerun.com.evil.net/a.jpg":           false,
		"https://evil.net/https://img.hdhomerun.com/a.jpg":   false,
		`https://img.hdhomerun.com/a.jpg" onerror="alert(1)`: false,
		"": false,
	} {
		if got := guideImage(u) != ""; got != want {
			t.Errorf("%q: got %v", u, got)
		}
	}
}
