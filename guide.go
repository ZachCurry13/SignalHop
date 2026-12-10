package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const guideURL = "https://api.hdhomerun.com/api/guide.php"

type program struct {
	Title string `json:"title"`
	Start int64  `json:"start"` // unix seconds
	End   int64  `json:"end"`
}

// guide caches "now and next" per channel from SiliconDust's guide service.
type guide struct {
	dev *device
	url string

	mu      sync.Mutex
	fetched time.Time
	forHost string
	data    map[string][]program
}

const guideTTL = 15 * time.Minute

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
	g.fetched, g.forHost = time.Now(), t.Host // also caches failures, so a refusal isn't retried every page load
	data, err := g.fetch(t.Host)
	if err != nil {
		log.Printf("guide: %v", err)
		g.data = nil
		return nil
	}
	g.data = data
	return trimGuide(data)
}

func (g *guide) fetch(host string) (map[string][]program, error) {
	t, err := probe(host) // fresh DeviceAuth; the tuner renews it from time to time
	if err != nil || t.auth == "" {
		return nil, fmt.Errorf("tuner gave no guide access code (%v)", err)
	}
	req, _ := http.NewRequest(http.MethodGet, g.url+"?DeviceAuth="+url.QueryEscape(t.auth), nil)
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
		GuideNumber string
		Guide       []struct {
			StartTime, EndTime int64
			Title              string
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&raw); err != nil {
		return nil, fmt.Errorf("unreadable answer: %w", err)
	}
	out := map[string][]program{}
	for _, ch := range raw {
		for _, p := range ch.Guide {
			out[ch.GuideNumber] = append(out[ch.GuideNumber], program{Title: p.Title, Start: p.StartTime, End: p.EndTime})
		}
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
}
