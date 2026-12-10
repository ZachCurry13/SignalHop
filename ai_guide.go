package main

// The smart guide. The model only turns a question into search filters, and picks from a
// list it is given; the shows shown always come from the real guide, so none are made up.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// ask answers a question from the guide's next two days.
func (a *ai) ask(ctx context.Context, q string) (filters, []found, error) {
	all := a.g.upcoming()
	now := time.Now()
	ans, err := a.generate(ctx, a.st.get().AI.Model, askPrompt(q, kindsIn(all), now))
	if err != nil {
		return filters{}, nil, err
	}
	f, err := parseFilters(ans)
	if err != nil { // an answer in the wrong form: search for the question's own words instead
		f = filters{Words: strings.Fields(strings.ToLower(q))}
	}
	f = f.tidy(q, kindsIn(all))
	f.Days = daysIn(q, now, f.Days)
	if f.empty() {
		return f, nil, errors.New("the question did not turn into a search; try naming a kind of show, a day or a time")
	}
	var out []found
	last := 3
	if len(f.Words) > 0 {
		last = 1 // named something: never fall back to whole categories that do not mention it
	}
	for mode := 0; mode <= last && len(out) == 0; mode++ { // strictest first
		out = groupShows(all, now, func(ch string, p program) bool { return f.matches(ch, p, now, mode) })
	}
	return f, out[:min(len(out), 40)], nil
}

// --- Tonight: three picks from the shows on the given channels ---

type pick struct {
	Channel string `json:"channel"`
	Start   int64  `json:"start"`
	Title   string `json:"title"`
	Why     string `json:"why"`
}

type tonightCache struct {
	mu    sync.Mutex
	key   string
	at    time.Time
	picks []pick
}

// tonightShows lists shows starting from now (or 5 PM) to midnight on the channels, at most 40.
func tonightShows(all map[string][]program, chs []string, now time.Time) []airing {
	y, m, d := now.Date()
	from := max(now.Unix(), time.Date(y, m, d, 17, 0, 0, 0, now.Location()).Unix())
	to := time.Date(y, m, d+1, 0, 0, 0, 0, now.Location()).Unix()
	if from >= to-1800 { // late at night: the next five hours instead
		to = now.Add(5 * time.Hour).Unix()
	}
	var out []airing
	for _, ch := range chs {
		for _, p := range all[ch] {
			started := p.Start < now.Unix()-15*60 // well under way already
			if p.End > now.Unix() && p.Start < to && p.Start >= min(from, now.Unix()) && !started && !hasAny(p.Filter, "News") {
				out = append(out, airing{program: p, Channel: ch})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out[:min(len(out), 40)]
}

func tonightPrompt(list []airing) string {
	var b strings.Builder
	b.WriteString(`Pick the three most worth watching of these TV shows, preferring new episodes, movies and live events over repeats and infomercials.
Answer with JSON only: {"picks": [{"n": 0}, {"n": 0}, {"n": 0}]}, where n is the number in the list.
`)
	for i, s := range list {
		fmt.Fprintf(&b, "%d. %s", i, s.Title)
		if s.EpisodeTitle != "" {
			fmt.Fprintf(&b, ": %s", s.EpisodeTitle)
		}
		if s.First {
			b.WriteString(" (new)")
		}
		if len(s.Filter) > 0 {
			fmt.Fprintf(&b, " [%s]", strings.Join(s.Filter, ", "))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// parsePicks keeps only picks that point at a real show in the list.
func parsePicks(s string, list []airing) []pick {
	var v struct {
		Picks []struct {
			N int `json:"n"`
		} `json:"picks"`
	}
	json.Unmarshal([]byte(s), &v)
	seen := map[int]bool{}
	var out []pick
	for _, p := range v.Picks {
		if p.N < 0 || p.N >= len(list) || seen[p.N] || len(out) == 3 {
			continue
		}
		seen[p.N] = true
		s := list[p.N]
		out = append(out, pick{Channel: s.Channel, Start: s.Start, Title: s.Title, Why: whyWatch(s.program)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// tonight answers from a cache for an hour per set of channels.
func (a *ai) tonight(ctx context.Context, chs []string) ([]pick, error) {
	key := strings.Join(chs, ",")
	c := &a.tonightC
	c.mu.Lock()
	if c.key == key && time.Since(c.at) < time.Hour {
		defer c.mu.Unlock()
		return c.picks, nil
	}
	c.mu.Unlock()
	list := tonightShows(a.g.upcoming(), chs, time.Now())
	if len(list) == 0 {
		return nil, nil
	}
	ans, err := a.generate(ctx, a.st.get().AI.Model, tonightPrompt(list))
	if err != nil {
		return nil, err
	}
	picks := parsePicks(ans, list)
	c.mu.Lock()
	c.key, c.at, c.picks = key, time.Now(), picks
	c.mu.Unlock()
	return picks, nil
}

// whyWatch says what a pick is from the guide's own facts, never the model's words.
func whyWatch(p program) string {
	switch {
	case p.movie():
		return "Movie"
	case hasAny(p.Filter, "Sports"):
		return "Sports"
	case p.First:
		return "New episode"
	}
	return strings.Join(p.Filter, ", ")
}
