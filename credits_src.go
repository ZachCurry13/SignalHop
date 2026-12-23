package main

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (g *guide) onNow(channel string) *program {
	now := time.Now().Unix()
	for _, p := range g.get()[channel] {
		if p.Start <= now && p.End > now {
			return &p
		}
	}
	return nil
}

type tvPerson struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Image *struct {
		Medium string `json:"medium"`
	} `json:"image"`
}

type tvRole struct {
	Person    tvPerson `json:"person"`
	Character struct {
		Name string `json:"name"`
	} `json:"character"`
}

func (r tvRole) member(guest bool) castMember {
	m := castMember{ID: strconv.Itoa(r.Person.ID), Name: r.Person.Name, Role: r.Character.Name, Guest: guest}
	if r.Person.Image != nil {
		m.Image = r.Person.Image.Medium
	}
	return m
}

var epRe = regexp.MustCompile(`^S(\d+)E(\d+)$`)

// showCast: the series' main cast from TVmaze, then this episode's guest stars when the
// guide gives its season and number.
func showCast(ctx context.Context, s show) (castInfo, error) {
	var sh struct {
		ID       int    `json:"id"`
		Name     string `json:"name"`
		URL      string `json:"url"`
		Embedded struct {
			Cast []tvRole `json:"cast"`
		} `json:"_embedded"`
	}
	if err := getJSON(ctx, tvmazeBase+"/singlesearch/shows?embed=cast&q="+url.QueryEscape(s.Title), &sh); err != nil {
		return castInfo{}, err
	}
	if !sameTitle(sh.Name, s.Title) {
		return castInfo{}, errNotFound
	}
	out := castInfo{Title: sh.Name, Source: "tvmaze", Link: sh.URL, Cast: []castMember{}}
	if m := epRe.FindStringSubmatch(s.EpisodeNumber); m != nil {
		var ep struct {
			ID int `json:"id"`
		}
		var guests []tvRole
		se, _ := strconv.Atoi(m[1])
		n, _ := strconv.Atoi(m[2])
		if getJSON(ctx, fmt.Sprintf("%s/shows/%d/episodebynumber?season=%d&number=%d", tvmazeBase, sh.ID, se, n), &ep) == nil &&
			getJSON(ctx, fmt.Sprintf("%s/episodes/%d/guestcast", tvmazeBase, ep.ID), &guests) == nil {
			for _, r := range guests {
				out.Cast = append(out.Cast, r.member(true))
			}
		}
	}
	for _, r := range sh.Embedded.Cast {
		out.Cast = append(out.Cast, r.member(false))
	}
	if len(out.Cast) == 0 {
		return castInfo{}, errNotFound
	}
	return out, nil
}

func tvmazeCredits(ctx context.Context, id string) ([]credit, error) {
	var cs []struct {
		Embedded struct {
			Show struct {
				Name      string `json:"name"`
				Premiered string `json:"premiered"`
			} `json:"show"`
		} `json:"_embedded"`
	}
	if err := getJSON(ctx, tvmazeBase+"/people/"+id+"/castcredits?embed=show", &cs); err != nil {
		return nil, err
	}
	out := []credit{}
	for _, c := range cs {
		out = append(out, credit{Title: c.Embedded.Show.Name, Year: first4(c.Embedded.Show.Premiered)})
	}
	return newestFirst(out), nil
}

type sparqlAnswer struct {
	Results struct {
		Bindings []map[string]struct {
			Value string `json:"value"`
		} `json:"bindings"`
	} `json:"results"`
}

var filmYear = regexp.MustCompile(`^(\d{4}) .*\bfilm\b`)

// movieCast finds the film on Wikidata by title (nearest year to the guide's), then its cast.
func movieCast(ctx context.Context, s show) (castInfo, error) {
	var found struct {
		Search []struct {
			ID          string `json:"id"`
			Label       string `json:"label"`
			Description string `json:"description"`
		} `json:"search"`
	}
	q := url.Values{"action": {"wbsearchentities"}, "search": {s.Title}, "language": {"en"}, "type": {"item"}, "limit": {"20"}, "format": {"json"}}
	if err := getJSON(ctx, wikidataAPI+"?"+q.Encode(), &found); err != nil {
		return castInfo{}, err
	}
	want := time.Unix(s.Airdate, 0).UTC().Year()
	best, gap := "", 1<<30
	for _, f := range found.Search {
		m := filmYear.FindStringSubmatch(f.Description)
		if m == nil || !strings.EqualFold(f.Label, s.Title) || !qID.MatchString(f.ID) {
			continue
		}
		y, _ := strconv.Atoi(m[1])
		d := max(y-want, want-y)
		if s.Airdate == 0 { // the guide has no date for films from before 1970: the first of those, else any
			d = min(max(y-1969, 0), 1)
		}
		if d < gap {
			best, gap = f.ID, d
		}
	}
	if best == "" {
		return castInfo{}, errNotFound
	}
	var a sparqlAnswer
	sq := `SELECT ?actor ?actorLabel ?charLabel ?img WHERE { wd:` + best + ` p:P161 ?st. ?st ps:P161 ?actor.
		OPTIONAL { ?st pq:P453 ?char } OPTIONAL { ?actor wdt:P18 ?img }
		SERVICE wikibase:label { bd:serviceParam wikibase:language "en". } } LIMIT 60`
	if err := getJSON(ctx, wikidataSPQL+"?query="+url.QueryEscape(sq), &a); err != nil {
		return castInfo{}, err
	}
	out := castInfo{Title: s.Title, Source: "wikidata", Link: "https://www.wikidata.org/wiki/" + best, Cast: []castMember{}}
	seen := map[string]bool{}
	for _, b := range a.Results.Bindings {
		id := strings.TrimPrefix(b["actor"].Value, "http://www.wikidata.org/entity/")
		if seen[id] || !qID.MatchString(id) {
			continue
		}
		seen[id] = true
		m := castMember{ID: id, Name: b["actorLabel"].Value, Role: b["charLabel"].Value}
		if img := b["img"].Value; img != "" {
			m.Image = strings.Replace(img, "http://", "https://", 1) + "?width=160"
		}
		out.Cast = append(out.Cast, m)
	}
	if len(out.Cast) == 0 {
		return castInfo{}, errNotFound
	}
	return out, nil
}

func wikidataCredits(ctx context.Context, id string) ([]credit, error) {
	var a sparqlAnswer
	sq := `SELECT DISTINCT ?w ?wLabel ?date WHERE { ?w wdt:P161 wd:` + id + `. OPTIONAL { ?w wdt:P577 ?date }
		SERVICE wikibase:label { bd:serviceParam wikibase:language "en". } } LIMIT 80`
	if err := getJSON(ctx, wikidataSPQL+"?query="+url.QueryEscape(sq), &a); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []credit{}
	for _, b := range a.Results.Bindings {
		if w := b["w"].Value; !seen[w] {
			seen[w] = true
			out = append(out, credit{Title: b["wLabel"].Value, Year: first4(b["date"].Value)})
		}
	}
	return newestFirst(out), nil
}

func first4(s string) string {
	if len(s) >= 4 {
		return s[:4]
	}
	return ""
}

func newestFirst(c []credit) []credit {
	sort.SliceStable(c, func(i, j int) bool { return c[i].Year > c[j].Year })
	if len(c) > 30 {
		c = c[:30]
	}
	return c
}
