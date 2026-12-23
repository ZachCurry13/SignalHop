package main

import (
	"cmp"
	"net/http"
	"slices"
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
	out := groupShows(all, now, func(_ string, p program) bool {
		return strings.Contains(strings.ToLower(p.Title), q) || strings.Contains(strings.ToLower(p.EpisodeTitle), q)
	})
	return out[:min(len(out), 40)] // two letters match hundreds (search.js says when there may be more)
}

// guideKinds are the guide's own show kinds offered as Browse buttons.
var guideKinds = []string{"Movies", "Sports", "News", "Kids"}

// byKind finds shows of one kind (the guide's Filter) in the next two days.
func byKind(all map[string][]program, kind string, now time.Time) []found {
	return groupShows(all, now, func(_ string, p program) bool { return contains(p.Filter, kind) })
}

// airings lists the shows that match and have not ended, soonest first; of two at the same time, the lower channel.
func airings(all map[string][]program, now time.Time, match func(ch string, p program) bool) []airing {
	var out []airing
	for ch, progs := range all {
		for _, p := range progs {
			if p.End > now.Unix() && match(ch, p) {
				out = append(out, airing{program: p, Channel: ch})
			}
		}
	}
	slices.SortFunc(out, func(a, b airing) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(len(a.Channel), len(b.Channel)), cmp.Compare(a.Channel, b.Channel))
	})
	return out
}

// groupShows collects the airings that match, grouped by show, soonest first.
func groupShows(all map[string][]program, now time.Time, match func(ch string, p program) bool) []found {
	byKey := map[string]*found{}
	var order []*found
	for _, a := range airings(all, now, match) {
		key := a.SeriesID
		if key == "" {
			key = "t:" + strings.ToLower(a.Title)
		}
		f := byKey[key]
		if f == nil {
			f = &found{Title: a.Title, SeriesID: a.SeriesID, Movie: a.movie()}
			byKey[key] = f
			order = append(order, f)
		}
		if len(f.Airings) < 30 {
			f.Airings = append(f.Airings, a)
		}
	}
	out := make([]found, 0, len(order))
	for _, f := range order {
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
			writeLong(w, r, byKind(g.upcoming(), k, time.Now()))
			return
		}
		q := r.URL.Query().Get("q")
		if n := len([]rune(strings.TrimSpace(q))); n < 2 || n > 60 {
			jsonError(w, http.StatusBadRequest, "type 2 to 60 letters")
			return
		}
		writeLong(w, r, searchGuide(g.upcoming(), q, time.Now()))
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
