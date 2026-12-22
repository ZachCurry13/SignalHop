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
