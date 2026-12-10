package main

// Picking a model: each model already on the Ollama server answers three fixed guide
// questions; the one that gets the most right wins, and speed only breaks a tie.
// Nothing is downloaded, and the last good model stays if no model passes.

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
)

var testKinds = []string{"Comedy", "Drama", "Kids", "Movies", "News", "Reality", "Sports"}

type pickTest struct {
	q  string
	ok func(f filters) bool
}

func hasWord(f filters, parts ...string) bool {
	for _, w := range f.Words {
		for _, p := range parts {
			if strings.Contains(w, p) {
				return true
			}
		}
	}
	return false
}

var pickTests = []pickTest{
	{"cooking shows this weekend", func(f filters) bool { return hasWord(f, "cook", "food", "chef", "kitchen") && len(f.Days) > 0 }},
	{"movies tonight", func(f filters) bool { return hasAny(f.Kinds, "Movies") && f.FromHour >= 16 }},
	{"the news tomorrow morning", func(f filters) bool {
		return (hasAny(f.Kinds, "News") || hasWord(f, "news")) && len(f.Days) == 1 && f.Days[0] == 1 && f.ToHour > 0 && f.ToHour <= 13
	}},
}

type modelScore struct {
	name   string
	passed int
	took   time.Duration // the slowest answer after the first, which may include loading
}

// pickModel tests every model and saves the best; it runs in the background.
func (a *ai) pickModel() {
	if !a.picking.CompareAndSwap(false, true) {
		return
	}
	defer a.picking.Store(false)
	ctx := context.Background()
	addr := a.st.get().AI.Ollama
	list, err := a.models(ctx, addr)
	if err != nil {
		a.pickNote.Store("Could not list the models: " + err.Error())
		return
	}
	var scores []modelScore
	for _, m := range list {
		if m.Size > 5_500_000_000 || strings.Contains(m.Name, "embed") { // too big for the GPU's share, or not a chat model
			continue
		}
		a.pickNote.Store(fmt.Sprintf("Testing %s (%d of %d)…", m.Name, len(scores)+1, len(list)))
		s := modelScore{name: m.Name}
		for i, t := range pickTests {
			began := time.Now()
			ans, err := a.generate(ctx, m.Name, askPrompt(t.q, testKinds, time.Now()))
			if err != nil {
				log.Printf("ai: %s: %v", m.Name, err)
				break
			}
			if i > 0 {
				s.took = max(s.took, time.Since(began))
			}
			if f, err := parseFilters(ans); err == nil && t.ok(f) {
				s.passed++
			}
		}
		scores = append(scores, s)
	}
	sort.Slice(scores, func(i, j int) bool {
		if scores[i].passed != scores[j].passed {
			return scores[i].passed > scores[j].passed
		}
		return scores[i].took < scores[j].took
	})
	var lines []string
	for _, s := range scores {
		lines = append(lines, fmt.Sprintf("%s: %d of %d right, %.1f s", s.name, s.passed, len(pickTests), s.took.Seconds()))
	}
	if len(scores) == 0 || scores[0].passed < 2 {
		a.pickNote.Store("No model answered well enough, so none was picked. " + strings.Join(lines, " · "))
		return
	}
	best := scores[0].name
	a.st.update(func(s *settings) { s.AI.Model = best })
	a.pickNote.Store("Picked " + best + ". " + strings.Join(lines, " · "))
	log.Printf("ai: picked %s (%s)", best, strings.Join(lines, "; "))
}
