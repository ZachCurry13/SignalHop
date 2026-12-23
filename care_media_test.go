package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Captions a restart interrupted are lined up again; with AI captions off they are forgotten.
func TestResumeCaptions(t *testing.T) {
	d := testDVR(t)
	d.capQ, d.ai = make(chan string, 5), newAI(&store{}, d.g)
	d.store.update(func(db *dvrDB) {
		db.Jobs = []*job{{ID: "a", File: "a.mkv", Captions: "making"}, {ID: "b", File: "b.mkv", Captions: "waiting"}, {ID: "c", File: "c.mkv", Captions: "made"}}
	})
	state := func(id string) (s string) { d.store.read(func(db *dvrDB) { s = db.job(id).Captions }); return s }
	d.ai.st.cfg.AI.Captions = true
	if d.resumeCaptions(); len(d.capQ) != 2 || state("a") != "waiting" || state("c") != "made" {
		t.Errorf("queued %d, a is %q", len(d.capQ), state("a"))
	}
	d.ai.st.cfg.AI.Captions = false
	if d.resumeCaptions(); len(d.capQ) != 2 || state("a") != "" {
		t.Errorf("with captions off: queued %d, a is %q", len(d.capQ), state("a"))
	}
}

// The part watched before Record was pressed: when it cannot be saved, the list says so.
func TestEarlierPartFails(t *testing.T) {
	d := testDVR(t)
	s := &session{id: "s", channel: "5.1", dir: filepath.Join(d.dir, "none"), keep: diskKeep}
	d.m.sessions["s"] = s
	d.saveEarlier("s", "5.1", -1)
	for i := 0; i < 100; i++ {
		time.Sleep(10 * time.Millisecond)
		found := false
		d.store.read(func(db *dvrDB) {
			found = len(db.Jobs) == 1 && db.Jobs[0].Status == "failed" && strings.HasPrefix(db.Jobs[0].Error, "Not saved: ")
		})
		if found {
			return
		}
	}
	t.Error("a failed earlier part left no trace")
}

// A clip keeps its own hold on the chunks, and escapes a quote in the folder's name.
func TestClipFromLive(t *testing.T) {
	d := testDVR(t)
	dir := filepath.Join(d.dir, "it's")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "index.m3u8"), []byte("#EXTM3U\n#EXTINF:1.0,\nseg00000.ts\n#EXTINF:1.0,\nseg00001.ts\n"), 0o600)
	if err := runLow(context.Background(), strings.Fields("-loglevel error -f lavfi -i testsrc=s=64x64:d=2:r=10 -c:v libx264 -g 10 -f segment -segment_time 1 -reset_timestamps 0 "+strings.ReplaceAll(filepath.Join(dir, "seg%05d.ts"), " ", ""))); err != nil {
		t.Skip("no ffmpeg here")
	}
	j, err := d.clipLive(context.Background(), &session{dir: dir, keep: 600, channel: "5.1"}, 2, 0, "Mine")
	if err != nil || !j.clip() || j.Length < 1.5 {
		t.Fatalf("clip: %+v, %v", j, err)
	}
	if left, _ := os.ReadDir(filepath.Join(d.work, "tmp")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}
