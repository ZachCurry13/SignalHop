package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"
)

// feedInfo describes a shared tuner connection for the tuner list.
type feedInfo struct {
	tag     string // stops the whole feed (see stopTag)
	started time.Time
	kinds   map[string]int // readers by kind
}

func (h *hub) snapshot() map[string]feedInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[string]feedInfo{}
	for ch, f := range h.feeds {
		k := map[string]int{}
		for t := range f.taps {
			k[t.kind]++
		}
		out[ch] = feedInfo{tag: streamTag(f.id), started: f.started, kinds: k}
	}
	return out
}

// has says whether the channel has a tuner already, so one more reader needs none.
func (h *hub) has(channel string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.feeds[channel] != nil
}

// takeable lists feeds a recording may take over, oldest first: none that records.
func (h *hub) takeable() []*feed {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []*feed
	for _, f := range h.feeds {
		rec := false
		for t := range f.taps {
			rec = rec || t.kind == "recording"
		}
		if !rec {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].started.Before(out[j].started) })
	return out
}

// takeOver ends the oldest feed that isn't recording, so a recording can use its tuner.
func (h *hub) takeOver() (string, bool) {
	fs := h.takeable()
	if len(fs) == 0 {
		return "", false
	}
	h.stopFeed(fs[0])
	return fs[0].channel, true
}

// nextTakeOver is the channel takeOver would stop, for the warning a minute before.
func (h *hub) nextTakeOver() string {
	if fs := h.takeable(); len(fs) > 0 {
		return fs[0].channel
	}
	return ""
}

// stopTag stops the feed with this tag: everyone watching that tuner. False if none.
func (h *hub) stopTag(tag string) bool {
	h.mu.Lock()
	var hit *feed
	for _, f := range h.feeds {
		if streamTag(f.id) == tag {
			hit = f
		}
	}
	h.mu.Unlock()
	if hit == nil {
		return false
	}
	h.stopFeed(hit)
	return true
}

func (h *hub) stopFeed(f *feed) {
	h.end(f)
	select {
	case <-f.gone:
	case <-time.After(3 * time.Second):
	}
}

func (h *hub) httpConnect(ctx context.Context, channel string) (io.ReadCloser, error) {
	u := h.dev.streamURL(channel)
	if u == "" {
		return nil, errors.New("no tuner found yet")
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	resp, err := streamClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		if resp.StatusCode == http.StatusServiceUnavailable {
			return nil, errTunersBusy
		}
		return nil, fmt.Errorf("tuner answered %s", resp.Status)
	}
	return resp.Body, nil
}

// join reads a channel's feed only if one is already running: it never takes a tuner.
func (h *hub) join(channel, kind string) *tap {
	h.mu.Lock()
	defer h.mu.Unlock()
	f := h.feeds[channel]
	if f == nil {
		return nil
	}
	select {
	case <-f.ready:
	default:
		return nil
	}
	if f.err != nil {
		return nil
	}
	t := &tap{h: h, f: f, kind: kind, data: make(chan []byte, 1024), done: make(chan struct{})}
	f.taps[t] = true
	return t
}

// othersOn says whether anything besides readers of this kind uses the channel's feed.
func (h *hub) othersOn(channel, kind string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	f := h.feeds[channel]
	if f == nil {
		return false
	}
	for t := range f.taps {
		if t.kind != kind {
			return true
		}
	}
	return false
}
