package main

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"
)

// tunerControl picks the HDHomeRun to use: HDHR_IP if set, else the saved one, else discovery.
type tunerControl struct {
	dev      *device
	streams  *manager
	store    *store
	fixed    string // HDHR_IP; when set, the page cannot change the tuner
	cloudURL string

	mu     sync.Mutex
	found  []tunerInfo
	search sync.Mutex // one discovery at a time
}

func (c *tunerControl) startup(ctx context.Context) {
	if c.fixed != "" {
		t, err := probe(c.fixed)
		if err != nil {
			log.Printf("WARNING: HDHR_IP %s did not answer like an HDHomeRun (%v); using it anyway.", c.fixed, err)
			c.dev.use(&tunerInfo{Host: c.fixed, Name: "HDHomeRun"})
		}
		for err != nil { // its name and number of tuners come once it answers
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
				t, err = probe(c.fixed)
			}
		}
		c.dev.use(t)
		return
	}
	cfg := c.store.get()
	if h := cfg.TunerHost; h != "" {
		if t, err := probe(h); err == nil && t.DeviceID == cfg.DeviceID {
			c.dev.use(t)
			log.Printf("Using saved tuner %s at %s", t.DeviceID, t.Host)
			return
		}
		log.Printf("Saved tuner at %s did not answer; searching.", h)
	}
	for c.discover() == nil {
		log.Printf("No HDHomeRun found; trying again in 30 seconds.")
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}

// discover searches the network and, if no tuner is in use yet, picks the saved or first one.
func (c *tunerControl) discover() *tunerInfo {
	c.search.Lock()
	defer c.search.Unlock()
	found := discover(c.cloudURL)
	c.mu.Lock()
	c.found = found
	saved := c.store.get().DeviceID
	c.mu.Unlock()
	if cur := c.dev.current(); cur != nil || len(found) == 0 {
		return cur
	}
	pick := found[0]
	for _, t := range found {
		if t.DeviceID == saved {
			pick = t
		}
	}
	c.dev.use(&pick)
	log.Printf("Found tuner %s (%s) at %s", pick.DeviceID, pick.Model, pick.Host)
	return &pick
}

// choose switches to the tuner at host and remembers it.
func (c *tunerControl) choose(host string) (*tunerInfo, error) {
	t, err := probe(host)
	if err != nil {
		return nil, err
	}
	c.streams.stopAll() // viewers' streams belong to the old tuner
	c.dev.use(t)
	if err := c.store.update(func(s *settings) { s.TunerHost, s.DeviceID = t.Host, t.DeviceID }); err != nil {
		log.Printf("Tuner choice %v", err)
	}
	log.Printf("Switched to tuner %s at %s", t.DeviceID, t.Host)
	return t, nil
}

func (c *tunerControl) state() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	return map[string]any{
		"current": c.dev.current(),
		"found":   c.found,
		"fixed":   c.fixed != "",
		"saves":   c.store.usable,
	}
}

func (c *tunerControl) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tuner", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, c.state())
	})
	mux.HandleFunc("POST /api/tuner/search", func(w http.ResponseWriter, _ *http.Request) {
		c.discover()
		writeJSON(w, http.StatusOK, c.state())
	})
	mux.HandleFunc("POST /api/tuner", func(w http.ResponseWriter, r *http.Request) {
		if c.fixed != "" {
			jsonError(w, http.StatusConflict, "The tuner is set by HDHR_IP; remove it from the app settings to choose here.")
			return
		}
		var req struct{ Host string }
		if !readBody(w, r, &req) {
			return
		}
		if _, err := c.choose(req.Host); err != nil {
			jsonError(w, http.StatusBadGateway, "No HDHomeRun at that address: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, c.state())
	})
}
