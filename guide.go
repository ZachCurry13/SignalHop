package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

const guideURL = "https://api.hdhomerun.com/api/guide.php"

type program struct {
	show
	Start int64 `json:"start"` // unix seconds
	End   int64 `json:"end"`
}

// guide caches "now and next" per channel from SiliconDust's guide service.
type guide struct {
	dev *device
	url string

	mu      sync.Mutex
	fetched time.Time
	forHost string
	fails   int // in a row
	data    map[string][]program

	logoMu sync.Mutex
	logos  map[string]string // GuideNumber -> channel logo, from the latest guide page

	longMu   sync.Mutex // separate, so slow paging never holds up the page's guide
	longAt   time.Time  // two-day guide for scheduling, refreshed hourly
	longHost string
	longMiss int // failures in a row
	long     map[string][]program
}

const (
	guideTTL = 15 * time.Minute
	longTTL  = time.Hour // the two-day guide
)

// retryIn is the wait after a number of failures in a row: 2 minutes, then 4, 8 and so on up to ttl.
func retryIn(fails int, ttl time.Duration) time.Duration {
	return min(ttl, 2*time.Minute<<min(fails, 10))
}

// get returns now/next per GuideNumber; empty when the service is unreachable or refuses.
func (g *guide) get() map[string][]program {
	t := g.dev.current()
	if t == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.forHost == t.Host && time.Since(g.fetched) < guideTTL {
		return trimGuide(g.data)
	}
	if g.forHost != t.Host {
		g.data = nil // another tuner's guide
	}
	g.fetched, g.forHost = time.Now(), t.Host
	data, err := g.fetch(t.Host, 0)
	if err != nil { // the last guide stays, and the service is asked again soon, but not at every page load
		log.Printf("guide: %v", err)
		g.fetched = g.fetched.Add(retryIn(g.fails, guideTTL) - guideTTL)
		g.fails++
		return trimGuide(g.data)
	}
	g.data, g.fails = data, 0
	return trimGuide(data)
}

// fetch asks the guide service for one page of shows, from start (0: from now).
func (g *guide) fetch(host string, start int64) (map[string][]program, error) {
	t, err := probe(host) // fresh DeviceAuth; the tuner renews it from time to time
	if err != nil || t.auth == "" {
		return nil, fmt.Errorf("tuner gave no guide access code (%v)", err)
	}
	u := g.url + "?DeviceAuth=" + url.QueryEscape(t.auth)
	if start > 0 {
		u += "&Start=" + strconv.FormatInt(start, 10)
	}
	req, _ := http.NewRequest(http.MethodGet, u, nil)
	req.Header.Set("User-Agent", "SignalHop")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("service answered %s", resp.Status)
	}
	var raw []struct {
		GuideNumber, ImageURL string
		Guide                 []struct {
			StartTime, EndTime, OriginalAirdate                              int64
			Title, EpisodeTitle, EpisodeNumber, SeriesID, Synopsis, ImageURL string
			First                                                            int
			Filter                                                           []string
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("unreadable answer: %w", err)
	}
	out := map[string][]program{}
	logos := map[string]string{}
	for _, ch := range raw {
		if img := guideImage(ch.ImageURL); img != "" {
			logos[ch.GuideNumber] = img
		}
		for _, p := range ch.Guide {
			out[ch.GuideNumber] = append(out[ch.GuideNumber], program{Start: p.StartTime, End: p.EndTime, show: show{
				Title: p.Title, EpisodeTitle: p.EpisodeTitle, EpisodeNumber: p.EpisodeNumber, SeriesID: p.SeriesID,
				Synopsis: p.Synopsis, Airdate: p.OriginalAirdate, First: p.First == 1, Filter: p.Filter, Image: guideImage(p.ImageURL)}})
		}
	}
	if len(logos) > 0 {
		g.logoMu.Lock()
		g.logos = logos
		g.logoMu.Unlock()
	}
	return out, nil
}

// guideWindow is how far ahead the guide view shows.
const guideWindow = 3 * time.Hour

// trimGuide keeps the programs of the next three hours, and at least now and next.
func trimGuide(all map[string][]program) map[string][]program {
	now := time.Now().Unix()
	until := time.Now().Add(guideWindow).Unix()
	out := map[string][]program{}
	for num, list := range all {
		for _, p := range list {
			if p.End > now && (p.Start < until || len(out[num]) < 2) {
				out[num] = append(out[num], p)
			}
		}
	}
	return out
}

func (g *guide) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/guide", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, g.get())
	})
	g.registerLogos(mux)
	g.registerScore(mux)
	g.registerCredits(mux)
	// About two days ahead, for the TV guide grid; the same pages scheduling uses.
	mux.HandleFunc("GET /api/guide/ahead", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, aheadOnly(g.upcoming(), time.Now().Unix()))
	})
}
