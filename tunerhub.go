package main

// Tuner sharing: every viewer, recording and Plex stream of one channel reads the
// same connection to the tuner, so a channel costs one tuner however many watch it.

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

var errTunersBusy = errors.New("all tuners are busy")

// streamClient waits at most 10 s for the tuner to answer; the stream itself runs for hours.
var streamClient = &http.Client{Transport: &http.Transport{
	DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
	ResponseHeaderTimeout: 10 * time.Second,
}}

type hub struct {
	dev     *device
	connect func(ctx context.Context, channel string) (io.ReadCloser, error) // the tuner's stream; tests replace it
	yield   func() bool                                                      // frees tuners held only to start fast (ready.go); true if it freed any

	mu    sync.Mutex
	feeds map[string]*feed
	freed atomic.Int64 // unix nanos of the last time a tuner was given up
}

const freeing = 2 * time.Second // a tuner just given up may be refused this long

// feed is one tuner connection and the readers sharing it.
type feed struct {
	id, channel string
	started     time.Time
	cancel      context.CancelFunc
	ready, gone chan struct{} // connected (or failed); connection closed
	err         error         // why connecting failed, set before ready closes
	taps        map[*tap]bool
	bytes       atomic.Int64 // read from the tuner so far (stats.go)
}

// tap is one reader of a feed. Close it when done; the last Close frees the tuner.
type tap struct {
	h      *hub
	f      *feed
	kind   string // "viewer", "recording" or "plex"
	data   chan []byte
	done   chan struct{}
	once   sync.Once
	closed bool // data closed (feed ended or reader too slow); guarded by h.mu
	rest   []byte
}

func newHub(dev *device) *hub {
	h := &hub{dev: dev, feeds: map[string]*feed{}}
	h.connect = h.httpConnect
	return h
}

// open joins the channel's feed, connecting to the tuner if nobody watches it yet. When all
// tuners are busy it asks for those only kept ready, and gives one just given up time to be free.
func (h *hub) open(ctx context.Context, channel, kind string) (*tap, error) {
	for {
		t, err := h.openOnce(ctx, channel, kind)
		if !errors.Is(err, errTunersBusy) {
			return t, err
		}
		if gave := h.yield != nil && h.yield(); !gave && time.Since(time.Unix(0, h.freed.Load())) > freeing {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func (h *hub) openOnce(ctx context.Context, channel, kind string) (*tap, error) {
	h.mu.Lock()
	f := h.feeds[channel]
	if f == nil {
		fctx, cancel := context.WithCancel(context.Background())
		f = &feed{id: newID(), channel: channel, started: time.Now(), cancel: cancel,
			ready: make(chan struct{}), gone: make(chan struct{}), taps: map[*tap]bool{}}
		h.feeds[channel] = f
		go h.run(fctx, f)
	}
	t := &tap{h: h, f: f, kind: kind, data: make(chan []byte, 1024), done: make(chan struct{})}
	f.taps[t] = true
	h.mu.Unlock()
	select {
	case <-f.ready:
	case <-ctx.Done():
		t.Close()
		return nil, ctx.Err()
	}
	if f.err != nil {
		t.Close()
		return nil, f.err
	}
	return t, nil
}

// run copies the tuner's stream to every tap until the last one leaves or the stream ends.
func (h *hub) run(ctx context.Context, f *feed) {
	defer close(f.gone)
	defer func() {
		if !errors.Is(f.err, errTunersBusy) { // it had a tuner, or was getting one
			h.freed.Store(time.Now().UnixNano())
		}
	}()
	defer h.end(f)
	body, err := h.connect(ctx, f.channel)
	if err != nil {
		f.err = err
		close(f.ready)
		return
	}
	defer body.Close()
	close(f.ready)
	stall := time.AfterFunc(15*time.Second, f.cancel) // a silent tuner ends the feed
	defer stall.Stop()
	for {
		b := make([]byte, 64<<10) // shared read-only by all taps, so a fresh buffer each time
		n, err := body.Read(b)
		if n > 0 {
			stall.Reset(15 * time.Second)
			f.bytes.Add(int64(n))
			h.send(f, b[:n])
		}
		if err != nil {
			return
		}
	}
}

func (h *hub) send(f *feed, b []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for t := range f.taps {
		select {
		case t.data <- b:
		default: // a reader 1024 chunks behind would delay everyone: drop it
			delete(f.taps, t)
			t.stop()
		}
	}
}

// end closes every tap of a feed and forgets it.
func (h *hub) end(f *feed) {
	f.cancel()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.feeds[f.channel] == f {
		delete(h.feeds, f.channel)
	}
	for t := range f.taps {
		t.stop()
	}
	clear(f.taps)
}

func (t *tap) stop() { // caller holds h.mu
	if !t.closed {
		t.closed = true
		close(t.data)
	}
}

func (t *tap) Read(p []byte) (int, error) {
	for len(t.rest) == 0 {
		select {
		case b, ok := <-t.data:
			if !ok {
				return 0, io.EOF
			}
			t.rest = b
		case <-t.done:
			return 0, io.EOF
		}
	}
	n := copy(p, t.rest)
	t.rest = t.rest[n:]
	return n, nil
}

// Close leaves the feed. The last reader to leave closes the tuner connection and
// waits briefly for it, so the tuner is free for whatever starts next. The score bar's
// listener (breaks.go) does not count: it leaves with the last real reader.
func (t *tap) Close() error {
	t.once.Do(func() {
		close(t.done)
		h, f := t.h, t.f
		h.mu.Lock()
		delete(f.taps, t)
		last := true
		for o := range f.taps {
			last = last && o.kind == "breaks"
		}
		if last && h.feeds[f.channel] == f {
			delete(h.feeds, f.channel) // from here on nobody can join it
		}
		h.mu.Unlock()
		if last {
			h.stopFeed(f)
		}
	})
	return nil
}
