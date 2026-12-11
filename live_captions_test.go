package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLiveCaptionPieces(t *testing.T) {
	dir := ramDir(t)
	for _, n := range []string{"seg00001.ts", "seg00002.ts", "seg00003.ts", "seg00004.ts"} {
		os.WriteFile(filepath.Join(dir, n), nil, 0o600)
	}
	base := func(ps []string) (out []string) {
		for _, p := range ps {
			out = append(out, filepath.Base(p))
		}
		return
	}
	// the newest (still being written) is left out, and so is what was heard already
	if got := base(newSegments(dir, "seg00001.ts", 8)); !reflect.DeepEqual(got, []string{"seg00002.ts", "seg00003.ts"}) {
		t.Fatalf("segments: %v", got)
	}
	if got := base(newSegments(dir, "", 2)); !reflect.DeepEqual(got, []string{"seg00002.ts", "seg00003.ts"}) {
		t.Fatalf("at most 2: %v", got)
	}
	srt := "1\n00:00:00,000 --> 00:00:02,000\n[BLANK_AUDIO]\n\n2\n00:00:02,000 --> 00:00:04,000\n Good evening.\n\n3\n00:00:04,000 --> 00:00:05,000\n(music)\n\n4\n00:00:05,000 --> 00:00:06,000\nHere is the news.\n"
	if got := spoken([]byte(srt)); got != "Good evening. Here is the news." {
		t.Fatalf("spoken: %q", got)
	}
	c := &liveCap{}
	for _, l := range []string{"one", "two", "three"} {
		c.set(l, "")
	}
	if got := c.get()["lines"]; !reflect.DeepEqual(got, []string{"two", "three"}) {
		t.Fatalf("lines: %v", got)
	}
}
