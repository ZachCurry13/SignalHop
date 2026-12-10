package main

import (
	"context"
	"encoding/binary"
	"hash/crc32"
	"io"
	"sync/atomic"
	"testing"
	"time"
)

// fakeStream streams endless bytes and counts connections, like a tuner per channel.
func fakeStream(conns *atomic.Int32) func(ctx context.Context, channel string) (io.ReadCloser, error) {
	return func(ctx context.Context, channel string) (io.ReadCloser, error) {
		conns.Add(1)
		r, w := io.Pipe()
		go func() {
			defer w.Close()
			b := make([]byte, 1316)
			for ctx.Err() == nil {
				if _, err := w.Write(b); err != nil {
					return
				}
				time.Sleep(time.Millisecond)
			}
		}()
		go func() { <-ctx.Done(); r.Close() }()
		return r, nil
	}
}

func TestOneTunerPerChannel(t *testing.T) {
	var conns atomic.Int32
	h := newHub(&device{})
	h.connect = fakeStream(&conns)
	ctx := context.Background()
	a, err := h.open(ctx, "6.4", "viewer")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := h.open(ctx, "6.4", "plex")
	c, _ := h.open(ctx, "5.2", "viewer")
	if conns.Load() != 2 {
		t.Fatalf("%d tuner connections for 2 channels", conns.Load())
	}
	buf := make([]byte, 100)
	for _, tp := range []*tap{a, b} {
		if n, err := tp.Read(buf); n == 0 || err != nil {
			t.Fatalf("shared reader got %d, %v", n, err)
		}
	}
	a.Close()
	if len(h.snapshot()) != 2 {
		t.Error("closing one of two readers ended the shared feed")
	}
	b.Close()
	c.Close()
	if len(h.snapshot()) != 0 {
		t.Error("feeds left after every reader closed")
	}
}

func TestTakeOverSparesRecordings(t *testing.T) {
	var conns atomic.Int32
	h := newHub(&device{})
	h.connect = fakeStream(&conns)
	ctx := context.Background()
	rec, _ := h.open(ctx, "4.1", "recording")
	defer rec.Close()
	time.Sleep(5 * time.Millisecond)
	view, _ := h.open(ctx, "2.1", "viewer")
	if ch := h.nextTakeOver(); ch != "2.1" {
		t.Fatalf("next takeover = %q, want the viewer's 2.1", ch)
	}
	if ch, ok := h.takeOver(); !ok || ch != "2.1" {
		t.Fatalf("took over %q", ch)
	}
	buf := make([]byte, 1<<20)
	for {
		if _, err := view.Read(buf); err != nil {
			break // the viewer's stream ended
		}
	}
	if _, ok := h.takeOver(); ok {
		t.Error("a recording's tuner was taken over")
	}
}

func TestControlPacket(t *testing.T) {
	p := ctlPacket("/tuner0/channel", "none")
	if p[1] != 4 || int(p[3]) != len(p)-8 {
		t.Fatalf("header % x", p[:4])
	}
	if crc32.ChecksumIEEE(p[:len(p)-4]) != binary.LittleEndian.Uint32(p[len(p)-4:]) {
		t.Error("bad checksum")
	}
	reply := append([]byte{0, 5, 0, 0}, append([]byte{5, 6}, "busy!\x00"...)...)
	reply = append(reply, 0, 0, 0, 0)
	if err := ctlError(reply); err == nil || err.Error() != "busy!" {
		t.Errorf("error tag = %v", err)
	}
	if (&device{}).freeTuner("tuner0; rm") == nil {
		t.Error("bad tuner name accepted")
	}
}
