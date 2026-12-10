package main

import (
	"context"
	"io"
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
	a, err := m.play("5.1", o)
	if err != nil {
		t.Fatal(err)
	}
	m.park(a.id) // channel change: 5.1 stays ready
	b, err := m.play("5.1", o)
	if err != nil || b != a {
		t.Fatalf("coming back to 5.1 should reuse its ready stream (%v)", err)
	}
	if conns.Load() != 1 {
		t.Errorf("%d tuner connections, want 1", conns.Load())
	}

	// Two tuners: 5.1 kept ready, 6.1 watched; 7.1 needs a tuner, so 5.1 gives way.
	m.park(b.id)
	c, _ := m.play("6.1", o)
	d, err := m.play("7.1", o)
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

// twoTuners refuses a third channel at once, as a two-tuner device does.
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
		go func() { <-ctx.Done(); open.Add(-1) }()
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
