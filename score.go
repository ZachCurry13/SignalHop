package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The score bar: for a sports show on now, the game's score from ESPN's public
// scoreboard (no account; only the league is asked for). The page asks only while the
// bar is open. Unofficial: if ESPN changes or blocks it, the bar just says so.
var scoreBase = "https://site.api.espn.com/apis/site/v2/sports/"

// leagues maps words in a guide title to ESPN's scoreboard; the first match wins.
var leagues = [][2]string{
	{"college football", "football/college-football"}, {"nfl", "football/nfl"},
	{"wnba", "basketball/wnba"}, {"women's college basketball", "basketball/womens-college-basketball"},
	{"college basketball", "basketball/mens-college-basketball"},
	{"nba", "basketball/nba"}, {"nhl", "hockey/nhl"}, {"mlb", "baseball/mlb"},
}

type side struct {
	Team  string `json:"team"`
	Score string `json:"score"`
}

type score struct {
	Away  side   `json:"away"`
	Home  side   `json:"home"`
	State string `json:"state"` // pre, in or post
	Clock string `json:"clock"` // e.g. "3rd 4:12"
	Break bool   `json:"break"` // the channel seems to be in an ad break (breaks.go)
}

type espnBoard struct {
	Events []struct {
		Status struct {
			Type struct {
				State       string `json:"state"`
				ShortDetail string `json:"shortDetail"`
			} `json:"type"`
		} `json:"status"`
		Competitions []struct {
			Competitors []struct {
				HomeAway string `json:"homeAway"`
				Score    string `json:"score"`
				Team     struct {
					Name, Location, Abbreviation, ShortDisplayName string
				} `json:"team"`
			} `json:"competitors"`
		} `json:"competitions"`
	} `json:"events"`
}

type scores struct {
	mu    sync.Mutex
	at    map[string]time.Time
	board map[string]*espnBoard
	down  time.Time // after a timeout, wait before asking again
}

var scoreCache = &scores{at: map[string]time.Time{}, board: map[string]*espnBoard{}}

func (s *scores) get(ctx context.Context, league string) (*espnBoard, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b := s.board[league]; b != nil && time.Since(s.at[league]) < 30*time.Second {
		return b, nil
	}
	if time.Now().Before(s.down) {
		return nil, fmt.Errorf("the score service did not answer; trying again in a few minutes")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	addr := scoreBase + league + "/scoreboard"
	if strings.HasSuffix(league, "-college-basketball") {
		addr += "?groups=50&limit=400" // all of Division I; without this only ranked teams' games are listed
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	req.Header.Set("User-Agent", "SignalHop")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) { // not when the page just stopped asking
			s.down = time.Now().Add(5 * time.Minute)
		}
		return nil, fmt.Errorf("the score service could not be reached")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the score service answered %s", resp.Status)
	}
	var b espnBoard
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&b); err != nil {
		return nil, fmt.Errorf("the score service sent something unexpected")
	}
	s.board[league], s.at[league] = &b, time.Now()
	return &b, nil
}

// findGame picks the game whose team names appear in the show's titles.
func findGame(b *espnBoard, s show) (score, bool) {
	text := strings.ToLower(s.Title + " " + s.EpisodeTitle)
	best, bestHits := score{}, 0
	for _, e := range b.Events {
		if len(e.Competitions) == 0 {
			continue
		}
		var sc score
		hits := 0
		for _, c := range e.Competitions[0].Competitors {
			t := c.Team
			for _, n := range []string{t.Name, t.Location, t.ShortDisplayName} {
				if len(n) >= 3 && strings.Contains(text, strings.ToLower(n)) {
					hits++
					break
				}
			}
			sd := side{Team: t.Abbreviation, Score: c.Score}
			if c.HomeAway == "home" {
				sc.Home = sd
			} else {
				sc.Away = sd
			}
		}
		sc.State, sc.Clock = e.Status.Type.State, e.Status.Type.ShortDetail
		if hits > bestHits {
			best, bestHits = sc, hits
		}
	}
	return best, bestHits > 0
}

func leagueOf(s show) string {
	t := strings.ToLower(s.Title)
	for _, l := range leagues {
		if strings.Contains(t, l[0]) {
			return l[1]
		}
	}
	return ""
}

func (g *guide) registerScore(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/score", func(w http.ResponseWriter, r *http.Request) {
		ch := r.URL.Query().Get("channel")
		now := time.Now().Unix()
		var on *program
		for _, p := range g.get()[ch] {
			if p.Start <= now && p.End > now {
				on = &p
			}
		}
		if on == nil || leagueOf(on.show) == "" {
			jsonError(w, http.StatusNotFound, "no NFL, college, NBA, WNBA, NHL or MLB game on this channel now")
			return
		}
		b, err := scoreCache.get(r.Context(), leagueOf(on.show))
		if err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		sc, ok := findGame(b, on.show)
		if !ok {
			jsonError(w, http.StatusNotFound, "this game is not on the scoreboard")
			return
		}
		sc.Break = liveBreaks != nil && liveBreaks.inBreak(ch)
		writeJSON(w, http.StatusOK, sc)
	})
}
