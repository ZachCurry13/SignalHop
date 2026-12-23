package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Cast and credits for the show on now: TVmaze for TV shows, Wikidata for movies. Both
// are free and need no account; only the show's title (and season and episode, or a
// person's id) is sent. Answers are kept a day. Pictures load in the page straight from
// those sites. Live sports, news and local shows are usually not found.
var (
	tvmazeBase   = "https://api.tvmaze.com"
	wikidataAPI  = "https://www.wikidata.org/w/api.php"
	wikidataSPQL = "https://query.wikidata.org/sparql"
)

type castMember struct {
	ID    string `json:"id"` // TVmaze person number, or Wikidata Q-id
	Name  string `json:"name"`
	Role  string `json:"role,omitempty"`
	Image string `json:"image,omitempty"`
	Guest bool   `json:"guest,omitempty"` // guest star of this episode
}

type castInfo struct {
	Title  string       `json:"title"`
	Source string       `json:"source"` // tvmaze or wikidata
	Link   string       `json:"link,omitempty"`
	Cast   []castMember `json:"cast"`
}

type credit struct {
	Title string `json:"title"`
	Year  string `json:"year,omitempty"`
}

type creditsCache struct {
	mu   sync.Mutex
	at   map[string]time.Time
	val  map[string]any
	down time.Time // after a timeout, ask nothing for a few minutes
}

var credits = &creditsCache{at: map[string]time.Time{}, val: map[string]any{}}

func (c *creditsCache) remember(key string, fetch func(context.Context) (any, error), ctx context.Context) (any, error) {
	c.mu.Lock()
	if v, ok := c.val[key]; ok && time.Since(c.at[key]) < 24*time.Hour {
		c.mu.Unlock()
		return v, nil
	}
	if time.Now().Before(c.down) {
		c.mu.Unlock()
		return nil, errors.New("the cast service did not answer; trying again in a few minutes")
	}
	c.mu.Unlock()
	v, err := fetch(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if errors.Is(err, context.DeadlineExceeded) {
		c.down = time.Now().Add(5 * time.Minute)
	}
	if err != nil {
		return nil, err
	}
	if len(c.val) > 500 { // a day of channel surfing is far less; keep it bounded
		clear(c.val)
		clear(c.at)
	}
	c.val[key], c.at[key] = v, time.Now()
	return v, nil
}

// getJSON fetches one outside answer, with a timeout and a size limit.
func getJSON(ctx context.Context, url string, into any) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "SignalHop (https://github.com/ZachCurry13/SignalHop)")
	req.Header.Set("Accept", "application/json, application/sparql-results+json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) { // not when the page just stopped asking
			return context.DeadlineExceeded
		}
		return errors.New("the cast service could not be reached")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the cast service answered %s", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(into); err != nil {
		return errors.New("the cast service sent something unexpected")
	}
	return nil
}

// sameTitle compares two titles by their letters and digits. The search answers with its
// nearest match, which for a local newscast is some other show, with the wrong people.
func sameTitle(a, b string) bool {
	plain := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, strings.ReplaceAll(s, "&", "and"))
	}
	return plain(a) == plain(b)
}

var errNotFound = errors.New("No cast list was found for this show")

var (
	tvmazeID = regexp.MustCompile(`^[0-9]{1,9}$`)
	qID      = regexp.MustCompile(`^Q[0-9]{1,12}$`)
)

func (g *guide) registerCredits(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/cast", func(w http.ResponseWriter, r *http.Request) {
		on := g.onNow(r.URL.Query().Get("channel"))
		if on == nil {
			jsonError(w, http.StatusNotFound, "The guide has nothing on this channel now")
			return
		}
		s := on.show
		v, err := credits.remember("show|"+s.Title+"|"+s.EpisodeNumber+"|"+fmt.Sprint(s.movie()), func(ctx context.Context) (any, error) {
			if s.movie() {
				return movieCast(ctx, s)
			}
			return showCast(ctx, s)
		}, r.Context())
		if err != nil {
			jsonError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, v)
	})
	mux.HandleFunc("GET /api/cast/person", func(w http.ResponseWriter, r *http.Request) {
		id, src := r.URL.Query().Get("id"), r.URL.Query().Get("source")
		var fetch func(context.Context) (any, error)
		switch {
		case src == "tvmaze" && tvmazeID.MatchString(id):
			fetch = func(ctx context.Context) (any, error) { return tvmazeCredits(ctx, id) }
		case src == "wikidata" && qID.MatchString(id):
			fetch = func(ctx context.Context) (any, error) { return wikidataCredits(ctx, id) }
		default:
			jsonError(w, http.StatusBadRequest, "unknown person")
			return
		}
		v, err := credits.remember("person|"+src+"|"+id, fetch, r.Context())
		if err != nil {
			jsonError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, v)
	})
}
