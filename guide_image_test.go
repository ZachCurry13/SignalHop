package main

import "testing"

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
