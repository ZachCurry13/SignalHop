package main

import (
	"context"
	"io"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestChannelKeptReady(t *testing.T) {
	var conns atomic.Int32
	m := newManager(ramDir(t), &device{}, 300*time.Millisecond)
	m.command = fakeFFmpeg
	m.hub.connect = twoTuners(fakeStream(&conns))
	o := encodeOpts{Quality: "high"}
	a, err := m.play(t.Context(), "5.1", o)
	if err != nil {
		t.Fatal(err)
	}
	m.park(a.id) // channel change: 5.1 stays ready
	b, err := m.play(t.Context(), "5.1", o)
	if err != nil || b != a {
		t.Fatalf("coming back to 5.1 should reuse its ready stream (%v)", err)
	}
	if conns.Load() != 1 {
		t.Errorf("%d tuner connections, want 1", conns.Load())
	}

	// Two tuners: 5.1 kept ready, 6.1 watched; 7.1 needs a tuner, so 5.1 gives way.
	m.park(b.id)
	c, _ := m.play(t.Context(), "6.1", o)
	d, err := m.play(t.Context(), "7.1", o)
	if err != nil {
		t.Fatalf("a channel kept ready must give up its tuner: %v", err)
	}
	select {
	case <-b.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the ready stream was not stopped")
	}

	// A ready stream ends by itself after readyHold; here, shortly past it.
	m.park(c.id)
	c.lastHit.Store(time.Now().Add(-time.Second).UnixNano())
	m.reapIdle()
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
		t.Fatal("an expired ready stream kept running")
	}
	if s := m.unpark(readyKey("6.1", o)); s != nil {
		t.Error("an ended stream was handed out")
	}
	m.stop(d.id)
	if readyKey("rec:x", encodeOpts{Quality: "high", File: "/x"}) != "" || readyKey("5.1", encodeOpts{Quality: "antenna"}) != "" {
		t.Error("recordings and antenna streams must not be kept ready")
	}
}

// Surfing: a viewer's own starts that are still under way must not hold every tuner against
// the channel picked last. Before 1.17 it was told that all tuners are busy.
func TestQuickChanges(t *testing.T) {
	m := newManager(ramDir(t), &device{}, time.Minute)
	m.command = func(ctx context.Context, _ string, _ encodeOpts, dir string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `sleep 0.5; echo '#EXTM3U' > "$1/index.m3u8"; exec sleep 30`, "sh", dir)
	}
	m.hub.connect = twoTuners(fakeStream(new(atomic.Int32)))
	defer m.stopAll()
	errs := make([]error, 5)
	var wg sync.WaitGroup
	for i, ch := range []string{"4.1", "5.1", "6.1", "7.1", "8.1"} {
		wg.Go(func() {
			ctx, done := m.turn(t.Context(), "tv")
			defer done()
			_, errs[i] = m.play(ctx, ch, encodeOpts{Quality: "high"})
		})
		time.Sleep(40 * time.Millisecond)
	}
	wg.Wait()
	if errs[4] != nil {
		t.Errorf("the channel picked last must play: %v", errs[4])
	}
	for i, err := range errs[:4] {
		if err == nil {
			t.Errorf("pick %d was not ended by the next one", i+1)
		}
	}
	if len(m.sessions) != 1 || len(m.opening) != 0 {
		t.Errorf("%d streams and %d starts left, want 1 and 0", len(m.sessions), len(m.opening))
	}
}

// twoTuners refuses a third channel at once, as a two-tuner device does; a tuner given up
// is free a moment later.
func twoTuners(next func(context.Context, string) (io.ReadCloser, error)) func(context.Context, string) (io.ReadCloser, error) {
	var open atomic.Int32
	return func(ctx context.Context, ch string) (io.ReadCloser, error) {
		if open.Add(1) > 2 {
			open.Add(-1)
			return nil, errTunersBusy
		}
		r, err := next(ctx, ch)
		if err != nil {
			open.Add(-1)
			return nil, err
		}
		go func() { <-ctx.Done(); time.Sleep(100 * time.Millisecond); open.Add(-1) }()
		return r, nil
	}
}

func TestGuideAhead(t *testing.T) {
	all := map[string][]program{"5.1": {{Start: 300, End: 400}, {Start: 100, End: 200}, {Start: 200, End: 300}}}
	got := aheadOnly(all, 250)["5.1"]
	if len(got) != 2 || got[0].Start != 200 || got[1].Start != 300 {
		t.Errorf("want the show on now then the next, sorted; got %+v", got)
	}
}
