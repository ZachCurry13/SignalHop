package main

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
)

func TestWatchMarks(t *testing.T) {
	log := strings.Join([]string{
		"[silencedetect] silence_start: 10.0",
		"[blackdetect] black_start:10.1 black_end:10.4 black_duration:0.3",
		"[silencedetect] silence_end: 10.5 | silence_duration: 0.5",        // the same moment: one mark
		"[blackdetect] black_start:40.0 black_end:40.2 black_duration:0.2", // black without silence
		"[silencedetect] silence_start: 70.0",
		"[silencedetect] silence_end: 70.4 | silence_duration: 0.4",
		"[blackdetect] black_start:70.1 black_end:70.3 black_duration:0.2", // silence first, then black
	}, "\n")
	n := 0
	watchMarks(strings.NewReader(log), func() { n++ })
	if n != 2 {
		t.Fatalf("marks = %d, want 2", n)
	}
}

func TestJoinNeverTakesATuner(t *testing.T) {
	h := newHub(&device{})
	if h.join("5.1", "breaks") != nil {
		t.Fatal("joined a channel nobody watches")
	}
	if h.othersOn("5.1", "breaks") {
		t.Fatal("no feed, so nobody else")
	}
}

func TestBreaksLeaveWithTheViewer(t *testing.T) {
	var conns atomic.Int32
	h := newHub(&device{})
	h.connect = fakeStream(&conns)
	v, err := h.open(context.Background(), "6.4", "viewer")
	if err != nil {
		t.Fatal(err)
	}
	b := h.join("6.4", "breaks")
	if b == nil || !h.othersOn("6.4", "breaks") || conns.Load() != 1 {
		t.Fatal("did not share the viewer's tuner")
	}
	v.Close()
	if h.othersOn("6.4", "breaks") {
		t.Fatal("the viewer left, but someone else still counts")
	}
	b.Close()
	if len(h.snapshot()) != 0 {
		t.Fatal("the tuner was kept for the break guess alone")
	}
}
