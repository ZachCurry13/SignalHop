package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// testDVR is a DVR on a folder in memory, with a made-up tuner showing 5.1 and 7.1.
func testDVR(t *testing.T) *dvr {
	t.Helper()
	root := ramDir(t)
	dev := fakeTuner(t, `[{"GuideNumber":"5.1","GuideName":"Five"},{"GuideNumber":"7.1","GuideName":"Seven"}]`)
	m := newManager(root, dev, time.Minute)
	m.hub.connect = fakeStream(new(atomic.Int32))
	d := openDVR(root, dev, m, &guide{dev: dev})
	d.g.longAt, d.g.longHost = time.Now(), dev.current().Host // an empty guide, never asked for online
	return d
}

func write(t *testing.T, path string) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o700)
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func gone(path string) bool { _, err := os.Stat(path); return os.IsNotExist(err) }

func TestDeleteRecording(t *testing.T) {
	d := testDVR(t)
	clip, raw := write(t, filepath.Join(d.dir, "Clips/a.mp4")), write(t, filepath.Join(d.work, "raw/b.ts"))
	os.MkdirAll(filepath.Join(d.dir, "stuck.mkv", "x"), 0o700) // cannot be deleted: a folder with something in it
	d.store.update(func(db *dvrDB) {
		db.Jobs = []*job{{ID: "a", Status: "done", File: "Clips/a.mp4"}, {ID: "b", Status: "processing", Raw: "raw/b.ts"},
			{ID: "c", Status: "done", File: "stuck.mkv"}, {ID: "d", Status: "done", File: "missing.mkv"}}
	})
	for _, id := range []string{"a", "b", "d"} {
		if err := d.deleteRecording(id); err != nil {
			t.Errorf("%s: %v", id, err)
		}
	}
	if !gone(clip) || !gone(raw) {
		t.Error("a clip's or a waiting recording's file was left on the disk")
	}
	if err := d.deleteRecording("c"); err == nil {
		t.Error("a file that stays should be reported")
	}
	d.store.read(func(db *dvrDB) {
		if len(db.Jobs) != 1 || db.Jobs[0].ID != "c" {
			t.Errorf("left in the list: %+v", db.Jobs)
		}
	})
}

// A conversion that is stopped (a restart) stays "processing" for the next start; a real
// failure says so. Deleting a recording while it converts ends the conversion.
func TestConversionStopped(t *testing.T) {
	d := testDVR(t)
	write(t, filepath.Join(d.work, "raw/a.ts")) // not a video, so converting it fails
	status := func() (s string) {
		d.store.read(func(db *dvrDB) {
			if j := db.job("a"); j != nil {
				s = j.Status + " " + j.Error
			}
		})
		return s
	}
	d.store.update(func(db *dvrDB) { db.Jobs = []*job{{ID: "a", Status: "processing", Raw: "raw/a.ts"}} })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if d.convert(ctx, "a"); status() != "processing " {
		t.Errorf("after a restart: %q", status())
	}
	if d.convert(context.Background(), "a"); !strings.HasPrefix(status(), "failed ") || !strings.HasSuffix(status(), ". The original broadcast file is kept.") {
		t.Errorf("after a failure: %q", status())
	}
}

func TestRecordAgain(t *testing.T) {
	d := testDVR(t)
	now := time.Now().Unix()
	p := program{Start: now + 3600, End: now + 7200, show: show{Title: "Show"}}
	d.g.long = map[string][]program{"5.1": {p}}
	for _, c := range []struct {
		status, raw string
		want        int // entries afterward
	}{{"scheduled", "", 1}, {"cancelled", "", 1}, {"missed", "", 1}, {"failed", "", 1}, {"failed", "raw/a.ts", 2}, {"done", "", 2}} {
		d.store.update(func(db *dvrDB) {
			db.Jobs = []*job{{ID: "a", Channel: "5.1", Start: p.Start, End: p.End, Status: c.status, Raw: c.raw, Error: "old"}}
		})
		if err := d.recordShow("5.1", p.Start); err != nil {
			t.Fatal(err)
		}
		d.store.read(func(db *dvrDB) {
			last := db.Jobs[len(db.Jobs)-1]
			if len(db.Jobs) != c.want || last.Status != "scheduled" {
				t.Errorf("%s: %d entries, last %s", c.status, len(db.Jobs), last.Status)
			}
		})
	}
}

// Nothing received: no empty file, no useless "Try again".
func TestFinishWithoutVideo(t *testing.T) {
	d := testDVR(t)
	raw := write(t, filepath.Join(d.work, "raw/a.ts"))
	d.store.update(func(db *dvrDB) { db.Jobs = []*job{{ID: "a", Status: "recording", Raw: "raw/a.ts"}} })
	d.finish("a", 0, io.EOF)
	d.store.read(func(db *dvrDB) {
		if j := db.job("a"); j.Status != "failed" || j.Raw != "" || !gone(raw) {
			t.Errorf("after no video: %+v", *j)
		}
	})
}

// A list that did not change is not written again, and a damaged one turns recording off and says why.
func TestRecordingsListFile(t *testing.T) {
	path := filepath.Join(ramDir(t), "dvr.json")
	s := openDVRStore(path)
	s.update(func(db *dvrDB) { db.Jobs = []*job{{ID: "a"}} })
	os.Remove(path)
	if s.update(func(*dvrDB) {}); !gone(path) {
		t.Error("an unchanged list was written again")
	}
	if s.update(func(db *dvrDB) { db.Jobs[0].Title = "x" }); gone(path) {
		t.Error("a changed list was not written")
	}
	root := ramDir(t)
	list := filepath.Join(root, ".signalhop", "dvr.json")
	os.MkdirAll(filepath.Dir(list), 0o700)
	os.WriteFile(list, []byte("{half"), 0o600)
	if d := openDVR(root, &device{}, newManager(root, &device{}, time.Minute), nil); d != nil || !strings.Contains(dvrOff, list+", is damaged") {
		t.Errorf("a damaged list: %v, %q", d, dvrOff)
	}
	if b, _ := os.ReadFile(list); string(b) != "{half" {
		t.Error("the damaged list was changed")
	}
}

func TestOldRulesStillRecord(t *testing.T) {
	first := time.Date(2020, 1, 6, 21, 0, 0, 0, time.Local) // a Monday, years ago
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local)  // a Wednesday
	for repeat, want := range map[string]int{"daily": 7, "weekdays": 5, "weekly": 1, "once": 0} {
		got := occurrences(&rule{Kind: "time", Start: first.Unix(), Minutes: 30, Repeat: repeat}, now, now.AddDate(0, 0, 7).Unix())
		if len(got) != want {
			t.Errorf("%s: %d in a week, want %d", repeat, len(got), want)
		}
		for _, s := range got {
			if at := time.Unix(s, 0); at.Hour() != 21 || (repeat == "weekly" && at.Weekday() != time.Monday) {
				t.Errorf("%s moved to %v", repeat, at)
			}
		}
	}
}

// Two recordings of one channel share a tuner.
func TestConflictsCountTuners(t *testing.T) {
	db := &dvrDB{Jobs: []*job{
		{ID: "1", Channel: "5.1", Start: 0, End: 100, Status: "scheduled"}, {ID: "2", Channel: "5.1", Start: 50, End: 150, Status: "scheduled"},
		{ID: "3", Channel: "7.1", Start: 60, End: 90, Status: "scheduled"}, {ID: "4", Channel: "9.1", Start: 70, End: 80, Status: "scheduled"},
	}}
	markConflicts(db, 2)
	if j := db.Jobs; j[0].Conflict || j[1].Conflict || j[2].Conflict || !j[3].Conflict {
		t.Errorf("conflicts: %v %v %v %v, want only the third channel", j[0].Conflict, j[1].Conflict, j[2].Conflict, j[3].Conflict)
	}
}

// A recording cut short by a restart, with no tuner found until its show was over, keeps its first part.
func TestCutShortRecordingIsKept(t *testing.T) {
	d := testDVR(t)
	now := time.Now().Unix()
	d.store.update(func(db *dvrDB) {
		db.Jobs = []*job{{ID: "a", Raw: "raw/a.ts", Start: now - 900, End: now - 600, Status: "scheduled"}, {ID: "b", Start: now - 900, End: now - 600, Status: "scheduled"}}
	})
	d.tick(time.Now())
	d.store.read(func(db *dvrDB) {
		if len(d.queue) != 1 || db.job("a").Status != "processing" || db.job("b").Status != "missed" {
			t.Errorf("queued %d, a is %s, b is %s", len(d.queue), db.job("a").Status, db.job("b").Status)
		}
	})
}
