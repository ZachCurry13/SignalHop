package main

import (
	"testing"
	"time"
)

func TestKeywordRule(t *testing.T) {
	game := show{Title: "NFL Football", EpisodeTitle: "Vikings at Bears", Filter: []string{"Sports"}}
	news := show{Title: "News at 10", EpisodeTitle: "Vikings preview"}
	team := &rule{Kind: "keyword", Title: "vikings", SportsOnly: true}
	if !keywordMatch(team, game) || keywordMatch(team, news) {
		t.Fatal("team rule should match the game only")
	}
	if !keywordMatch(&rule{Title: "Vikings"}, news) {
		t.Fatal("keyword rule should match any show")
	}
	now := time.Unix(10000, 0)
	db := &dvrDB{Rules: []*rule{{ID: "r", Kind: "keyword", Title: "vikings", SportsOnly: true}}}
	expandRules(db, map[string][]program{"4.1": {{show: game, Start: 11000, End: 20000}, {show: news, Start: 20000, End: 21000}}}, now)
	if len(db.Jobs) != 1 || db.Jobs[0].Title != "NFL Football" {
		t.Fatalf("jobs: %+v", db.Jobs)
	}
}

// An episode shown more than once is recorded the first time, on the lower channel when two show it at once.
func TestFirstAiringIsPlanned(t *testing.T) {
	now := time.Unix(10000, 0)
	s := show{Title: "Made Up", SeriesID: "S1", EpisodeNumber: "S01E05"}
	guide := map[string][]program{
		"5.2":  {{show: s, Start: 50000, End: 51000}},
		"11.1": {{show: s, Start: 20000, End: 21000}},
		"9.1":  {{show: s, Start: 20000, End: 21000}, {show: s, Start: 90000, End: 91000}},
		"20.1": {{show: s, Start: 40000, End: 41000}},
	}
	for range 50 { // a map is walked in a new order each time
		for _, r := range []*rule{{ID: "r", Kind: "series", SeriesID: "S1"}, {ID: "r", Kind: "keyword", Title: "made up"}} {
			db := &dvrDB{Rules: []*rule{r}}
			expandRules(db, guide, now)
			if len(db.Jobs) != 1 || db.Jobs[0].Channel != "9.1" || db.Jobs[0].Start != 20000 {
				t.Fatalf("%s rule planned %s at %d (%d jobs), want 9.1 at 20000", r.Kind, db.Jobs[0].Channel, db.Jobs[0].Start, len(db.Jobs))
			}
		}
	}
}

func TestPriorityConflicts(t *testing.T) {
	db := &dvrDB{
		Rules: []*rule{{ID: "low"}, {ID: "high", Priority: 2}},
		Jobs: []*job{
			{ID: "a", Channel: "2.1", Rule: "low", Status: "scheduled", Start: 100, End: 200},
			{ID: "b", Channel: "3.1", Rule: "low", Status: "scheduled", Start: 110, End: 200},
			{ID: "c", Channel: "4.1", Rule: "high", Status: "scheduled", Start: 150, End: 300},
			{ID: "d", Channel: "5.1", Rule: "low", Status: "scheduled", Start: 400, End: 500},
		},
	}
	markConflicts(db, 2)
	got := ""
	for _, j := range db.Jobs {
		if j.Conflict {
			got += j.ID
		}
	}
	if got != "b" { // c (high) and a (earlier) keep the two tuners; d does not overlap
		t.Fatalf("conflicts %q, want b", got)
	}
}
