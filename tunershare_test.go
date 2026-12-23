package main

import (
	"context"
	"io"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"
)

// The score bar's listener leaves with the last viewer, so the tuner is free at once.
func TestBreaksNeverHoldATuner(t *testing.T) {
	h := newHub(&device{})
	h.connect = fakeStream(new(atomic.Int32))
	v, err := h.open(context.Background(), "5.1", "viewer")
	if err != nil {
		t.Fatal(err)
	}
	b := h.join("5.1", "breaks")
	if v.Close(); h.has("5.1") {
		t.Error("the tuner is still held")
	}
	if _, err := io.Copy(io.Discard, b); err != nil {
		t.Error(err)
	}
	b.Close()
}

// Someone watching a channel shares its recording's tuner, and keeps watching when the recording ends.
func TestWatchingOutlivesTheRecording(t *testing.T) {
	d := testDVR(t)
	d.m.command = func(ctx context.Context, _ string, _ encodeOpts, dir string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo '#EXTM3U' > "$1/index.m3u8"; cat > /dev/null`, "sh", dir)
	}
	now := time.Now().Unix()
	j := job{ID: "a", Channel: "5.1", Start: now, End: now + 600, Status: "scheduled"}
	d.store.update(func(db *dvrDB) { db.Jobs = []*job{&j} })
	d.startRecording(j, 0)
	o, label, err := playSource(playRequest{Channel: "5.1", Quality: "high"}, d.dev, d)
	if err != nil {
		t.Fatal(err)
	}
	s, err := d.m.play(t.Context(), label, o)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(d.m.hub.snapshot()); n != 1 {
		t.Errorf("%d tuners in use, want one shared", n)
	}
	d.stopRecording("a")
	time.Sleep(50 * time.Millisecond)
	if s.ended.Load() {
		t.Error("the viewer's stream ended with the recording")
	}
	d.m.stop(s.id)
}
