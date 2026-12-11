package main

import (
	"path/filepath"
	"testing"
	"time"
)

// A restart during a recording: a show still on the air is planned again (the
// scheduler then starts it on its next pass, appending to the same file); one that has
// ended is kept and queued for converting; one waiting to convert is queued again.
func TestRecoverAfterRestart(t *testing.T) {
	path := filepath.Join(ramDir(t), "dvr.json")
	now := time.Now().Unix()
	st := openDVRStore(path)
	st.update(func(db *dvrDB) {
		db.Jobs = []*job{
			{ID: "onair", Status: "recording", Raw: "raw/onair.ts", Start: now - 600, End: now + 600},
			{ID: "ended", Status: "recording", Raw: "raw/ended.ts", Start: now - 7200, End: now - 3600},
			{ID: "converting", Status: "processing", Raw: "raw/converting.ts", Start: now - 9000, End: now - 8000},
		}
	})
	d := &dvr{store: openDVRStore(path), queue: make(chan string, 10)} // as after a restart: read back from disk
	d.recover()
	d.store.read(func(db *dvrDB) {
		if j := db.job("onair"); j.Status != "scheduled" || j.Raw != "raw/onair.ts" || j.Error == "" {
			t.Errorf("show on the air: %+v", *j)
		}
		if j := db.job("ended"); j.Status != "processing" || j.Error == "" {
			t.Errorf("ended show: %+v", *j)
		}
	})
	close(d.queue)
	var queued []string
	for id := range d.queue {
		queued = append(queued, id)
	}
	if len(queued) != 2 || queued[0] != "ended" || queued[1] != "converting" {
		t.Fatalf("queued %v, want ended and converting", queued)
	}
}
