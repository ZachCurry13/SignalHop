package main

// The smart guide's search filters: what the model makes of a question, corrected in code
// for what small models get wrong, and applied to the guide.

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// filters is what the model makes of a question.
type filters struct {
	Words    []string `json:"words"`    // any of these in the title, episode title or description
	Kinds    []string `json:"kinds"`    // guide categories, such as Movies or Sports
	Days     []int    `json:"days"`     // 0 today, 1 tomorrow, …
	FromHour int      `json:"fromHour"` // starts at or after this hour (0–23)
	ToHour   int      `json:"toHour"`   // and before this hour (1–24); 0 means no limit
	Channels []string `json:"channels"` // guide numbers
}

// kindsIn lists the guide's categories, so the model picks from real ones.
func kindsIn(all map[string][]program) []string {
	seen := map[string]bool{}
	var out []string
	for _, list := range all {
		for _, p := range list {
			for _, f := range p.Filter {
				if !seen[f] {
					seen[f] = true
					out = append(out, f)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

func askPrompt(q string, kinds []string, now time.Time) string {
	return fmt.Sprintf(`You turn a question about a TV guide into a search. Today is %s, %s.
Answer with JSON only, in this shape:
{"words": [], "kinds": [], "days": [], "fromHour": 0, "toHour": 0, "channels": []}
- words: lowercase words to find in show titles or descriptions, with a few close synonyms (at most 8). Leave out words like "show", "shows", "something", "watch", "on", "tonight".
- kinds: only from this list: %s. Empty if none fits.
- days: 0 is today, 1 tomorrow, up to 6. Empty means any day.
- fromHour and toHour: a time of day in 24-hour hours, such as 17 and 24 for "tonight" or 5 and 12 for "morning". Both 0 means any time.
- channels: channel numbers such as "9.1", only if the question names one.
Question: %q`, now.Format("Monday"), now.Format("15:04"), strings.Join(kinds, ", "), q)
}

// parseFilters reads the model's answer and drops anything out of range.
func parseFilters(s string) (filters, error) {
	var f filters
	if json.Unmarshal([]byte(s), &f) != nil {
		return f, errors.New("the model did not answer in the expected form")
	}
	var words []string
	for _, w := range f.Words {
		w = strings.ToLower(strings.TrimSpace(w))
		if utf8.RuneCountInString(w) >= 2 && len(words) < 8 {
			words = append(words, w)
		}
	}
	f.Words = words
	var days []int
	for _, d := range f.Days {
		if d >= 0 && d <= 6 {
			days = append(days, d)
		}
	}
	f.Days = days
	if f.FromHour < 0 || f.FromHour > 23 || f.ToHour < 0 || f.ToHour > 24 || (f.ToHour != 0 && f.ToHour <= f.FromHour) {
		f.FromHour, f.ToHour = 0, 0
	}
	return f, nil
}

func hasAny(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

// matches applies the filters to one show; now fixes what "today" means. mode says how
// words and kinds combine: 0 both must match, 1 words only, 2 kinds only, 3 either.
func (f filters) matches(ch string, p program, now time.Time, mode int) bool {
	if len(f.Channels) > 0 && !hasAny(f.Channels, ch) {
		return false
	}
	// Words or kinds: small models often give both for one idea ("movies" as a word and a kind).
	kindHit, wordHit := false, false
	for _, k := range p.Filter {
		kindHit = kindHit || hasAny(f.Kinds, k)
	}
	text := strings.ToLower(p.Title + " " + p.EpisodeTitle + " " + p.Synopsis)
	for _, w := range f.Words {
		wordHit = wordHit || strings.Contains(text, w)
	}
	needWord, needKind := len(f.Words) > 0, len(f.Kinds) > 0
	switch mode {
	case 0:
		if (needWord && !wordHit) || (needKind && !kindHit) {
			return false
		}
	case 1:
		if needWord && !wordHit {
			return false
		}
	case 2:
		if needKind && !kindHit {
			return false
		}
	default:
		if (needWord || needKind) && !wordHit && !kindHit {
			return false
		}
	}
	start := time.Unix(p.Start, 0).In(now.Location())
	if len(f.Days) > 0 {
		y, m, d := now.Date()
		day := int(time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, now.Location()).Sub(time.Date(y, m, d, 0, 0, 0, 0, now.Location())).Hours() / 24)
		ok := false
		for _, want := range f.Days {
			ok = ok || want == day
		}
		if !ok {
			return false
		}
	}
	if f.ToHour > 0 && (start.Hour() < f.FromHour || start.Hour() >= f.ToHour) {
		return false
	}
	return true
}

// empty is true when the model found nothing to search for.
func (f filters) empty() bool {
	return len(f.Words)+len(f.Kinds)+len(f.Days)+len(f.Channels) == 0 && f.ToHour == 0
}
