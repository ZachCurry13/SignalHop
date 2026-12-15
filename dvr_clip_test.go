package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Ten one-second chunks, 0 to 9. "Behind live" counts back from the end of chunk 9.
func TestLiveChunks(t *testing.T) {
	dir := t.TempDir()
	pl := "#EXTM3U\n"
	for n := 0; n < 10; n++ {
		pl += fmt.Sprintf("#EXTINF:1.0,\nseg%05d.ts\n", n)
	}
	os.WriteFile(filepath.Join(dir, "index.m3u8"), []byte(pl), 0o644)
	s := &session{dir: dir, keep: 600}
	cases := []struct {
		from, to float64
		first    string
		n        int
	}{
		{3, 0, "seg00007.ts", 3},    // the last three seconds
		{10, 7, "seg00000.ts", 3},   // the oldest three
		{100, 0, "seg00000.ts", 10}, // more than is kept: all of it
	}
	for _, c := range cases {
		files, total, err := s.liveChunks(c.from, c.to)
		if err != nil || len(files) != c.n || filepath.Base(files[0]) != c.first || total != float64(c.n) {
			t.Errorf("%v-%v: got %v (%v s) %v, want %d from %s", c.from, c.to, files, total, err, c.n, c.first)
		}
	}
	if _, _, err := s.liveChunks(5, 5); err == nil {
		t.Error("an empty span should fail")
	}
}
