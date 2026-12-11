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

// tunerStatus is one tuner's state from status.json; signal values are percentages.
type tunerStatus struct {
	Resource  string `json:"resource"`
	Channel   string `json:"channel,omitempty"`
	Name      string `json:"name,omitempty"`
	Frequency int64  `json:"frequency,omitempty"`
	Strength  int    `json:"strength"`
	Quality   int    `json:"quality"`
	Symbol    int    `json:"symbol"`
	User      string `json:"user,omitempty"`    // "recording", "me", "signalhop" (another viewer), "plex" (through SignalHop) or "other" (another app)
	Shared    int    `json:"shared,omitempty"`  // SignalHop viewers and Plex streams sharing this tuner
	Stream    string `json:"stream,omitempty"`  // tag for POST /api/tuner/stop
	Since     int64  `json:"since,omitempty"`   // unix seconds the SignalHop stream started
	Devices   string `json:"devices,omitempty"` // the kinds of device watching through SignalHop (usage.go)
	busy      bool
}

type tunerReport struct {
	InUse  int           `json:"inUse"`
	Total  int           `json:"total"`
	Tuners []tunerStatus `json:"tuners"`
	// Version of the running SignalHop, so an open page can tell it was updated.
	Version string      `json:"version,omitempty"`
	Soon    *soonNotice `json:"soon,omitempty"` // a recording about to take a tuner
}

// status reads which tuners are busy and how good their signal is.
func (d *device) status() (tunerReport, error) {
	var raw []struct {
		Resource, VctNumber, VctName, TargetIP                            string
		Frequency                                                         int64
		SignalStrengthPercent, SignalQualityPercent, SymbolQualityPercent int
	}
	var rep tunerReport
	if err := d.getJSON("/status.json", &raw); err != nil {
		return rep, err
	}
	rep.Tuners = []tunerStatus{}
	for _, t := range raw {
		if !strings.HasPrefix(t.Resource, "tuner") {
			continue
		}
		st := tunerStatus{Resource: t.Resource, Channel: t.VctNumber, Name: t.VctName, Frequency: t.Frequency,
			Strength: t.SignalStrengthPercent, Quality: t.SignalQualityPercent, Symbol: t.SymbolQualityPercent,
			// After Free tuner the old client's address stays listed with no channel: that tuner is free.
			busy: t.VctNumber != "" || (t.TargetIP != "" && t.Frequency != 0)}
		rep.Total++
		if st.busy {
			rep.InUse++
		}
		rep.Tuners = append(rep.Tuners, st)
	}
	return rep, nil
}

// streamURL is the tuner's raw MPEG-TS stream; it is always on port 5004.
// It is "" while no tuner is known (just after start, before discovery finishes).
func (d *device) streamURL(num string) string {
	t := d.current()
	if t == nil {
		return ""
	}
	h := t.Host
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	return "http://" + h + ":5004/auto/v" + num
}
