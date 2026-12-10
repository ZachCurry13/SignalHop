package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
)

// Channel is one entry of the tuner's lineup.json.
type Channel struct {
	GuideNumber string
	GuideName   string
}

type device struct {
	tuner  atomic.Pointer[tunerInfo] // nil until one is found or chosen
	client *http.Client

	mu     sync.Mutex
	lineup []Channel
}

const maxBody = 2 << 20 // lineup/status are a few KB; refuse anything absurd

var errNoTuner = errors.New("no HDHomeRun found yet; open Tuner to search again or enter its address")

func (d *device) current() *tunerInfo { return d.tuner.Load() }

// use switches to another tuner and forgets the old channel list.
func (d *device) use(t *tunerInfo) {
	d.mu.Lock()
	d.lineup = nil
	d.tuner.Store(t)
	d.mu.Unlock()
}

func (d *device) getJSON(path string, v any) error {
	t := d.current()
	if t == nil {
		return errNoTuner
	}
	resp, err := d.client.Get("http://" + t.Host + path)
	if err != nil {
		return fmt.Errorf("tuner unreachable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tuner answered %s for %s", resp.Status, path)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(v)
}

// channels returns the cached lineup, fetching it on first use or when refresh is set.
// A failed or empty fetch keeps the old list.
func (d *device) channels(refresh bool) ([]Channel, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.lineup != nil && !refresh {
		return d.lineup, nil
	}
	var fresh []Channel
	if err := d.getJSON("/lineup.json", &fresh); err != nil {
		return d.lineup, err
	}
	if len(fresh) == 0 {
		return d.lineup, errors.New("tuner returned an empty channel list; run a channel scan on it")
	}
	d.lineup = fresh
	return fresh, nil
}

func (d *device) hasChannel(num string) bool {
	list, _ := d.channels(false)
	for _, c := range list {
		if c.GuideNumber == num {
			return true
		}
	}
	return false
}

// tuners counts busy and total tuners from status.json.
func (d *device) tuners() (inUse, total int, err error) {
	var st []map[string]any
	if err = d.getJSON("/status.json", &st); err != nil {
		return 0, 0, err
	}
	for _, t := range st {
		if r, _ := t["Resource"].(string); !strings.HasPrefix(r, "tuner") {
			continue
		}
		total++
		_, tuned := t["VctNumber"]
		_, target := t["TargetIP"]
		if tuned || target {
			inUse++
		}
	}
	return inUse, total, nil
}

// streamURL is the tuner's raw MPEG-TS stream; it is always on port 5004.
func (d *device) streamURL(num string) string {
	h := d.current().Host // callers only stream channels from a loaded lineup
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	return "http://" + h + ":5004/auto/v" + num
}
