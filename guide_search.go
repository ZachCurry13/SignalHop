package main

import (
	"net/http"
	"sort"
	"strings"
	"time"
)

// airing is one showing of a show found by a search.
type airing struct {
	program
	Channel string `json:"channel"`
}

// found groups a search's airings by show (series, or title for one-offs).
type found struct {
	Title    string   `json:"title"`
	SeriesID string   `json:"seriesId,omitempty"`
	Movie    bool     `json:"movie,omitempty"`
	Airings  []airing `json:"airings"`
}

// searchGuide finds shows in the next two days whose title or episode title contains q.
func searchGuide(all map[string][]program, q string, now time.Time) []found {
	q = strings.ToLower(strings.TrimSpace(q))
	return groupShows(all, now, func(_ string, p program) bool {
		return strings.Contains(strings.ToLower(p.Title), q) || strings.Contains(strings.ToLower(p.EpisodeTitle), q)
	})
}

// guideKinds are the guide's own show kinds offered as Browse buttons.
var guideKinds = []string{"Movies", "Sports", "News", "Kids"}

// byKind finds shows of one kind (the guide's Filter) in the next two days.
func byKind(all map[string][]program, kind string, now time.Time) []found {
	return groupShows(all, now, func(_ string, p program) bool { return contains(p.Filter, kind) })
}

// groupShows collects the airings that match, grouped by show, soonest first.
func groupShows(all map[string][]program, now time.Time, match func(ch string, p program) bool) []found {
	byKey := map[string]*found{}
	var order []*found
	for ch, progs := range all {
		for _, p := range progs {
			if p.End <= now.Unix() || !match(ch, p) {
				continue
			}
			key := p.SeriesID
			if key == "" {
				key = "t:" + strings.ToLower(p.Title)
			}
			f := byKey[key]
			if f == nil {
				f = &found{Title: p.Title, SeriesID: p.SeriesID, Movie: p.movie()}
				byKey[key] = f
				order = append(order, f)
			}
			f.Airings = append(f.Airings, airing{program: p, Channel: ch})
		}
	}
	for _, f := range order {
		sort.Slice(f.Airings, func(i, j int) bool { return f.Airings[i].Start < f.Airings[j].Start })
		f.Airings = f.Airings[:min(len(f.Airings), 30)]
	}
	sort.Slice(order, func(i, j int) bool { return order[i].Airings[0].Start < order[j].Airings[0].Start })
	out := make([]found, 0, min(len(order), 40))
	for _, f := range order[:min(len(order), 40)] {
		out = append(out, *f)
	}
	return out
}

func (g *guide) registerSearch(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/guide/search", func(w http.ResponseWriter, r *http.Request) {
		if k := r.URL.Query().Get("kind"); k != "" {
			if !contains(guideKinds, k) {
				jsonError(w, http.StatusBadRequest, "unknown kind")
				return
			}
			writeJSON(w, http.StatusOK, byKind(g.upcoming(), k, time.Now()))
			return
		}
		q := r.URL.Query().Get("q")
		if n := len([]rune(strings.TrimSpace(q))); n < 2 || n > 60 {
			jsonError(w, http.StatusBadRequest, "type 2 to 60 letters")
			return
		}
		writeJSON(w, http.StatusOK, searchGuide(g.upcoming(), q, time.Now()))
	})
}

// aheadOnly drops shows that have ended and sorts each channel by start.
func aheadOnly(all map[string][]program, now int64) map[string][]program {
	out := map[string][]program{}
	for num, list := range all {
		for _, p := range list {
			if p.End > now {
				out[num] = append(out[num], p)
			}
		}
		sort.Slice(out[num], func(i, j int) bool { return out[num][i].Start < out[num][j].Start })
	}
	return out
}
