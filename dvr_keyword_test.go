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

// Games of the same two teams share a title: each one is recorded, a rerun of one is not.
func TestEveryGameIsPlanned(t *testing.T) {
	const day = 86400
	game := func(aired, start int64) program {
		return program{Start: start, End: start + 3*3600, show: show{Title: "Baseball", EpisodeTitle: "Reds at Blues", SeriesID: "SB", Airdate: aired}}
	}
	db := &dvrDB{Rules: []*rule{{ID: "r", Kind: "keyword", Title: "reds"}}}
	expandRules(db, map[string][]program{"4.1": {game(day, day+3600), game(day, day+9*3600), game(2*day, 2*day+3600)}}, time.Unix(day, 0))
	if len(db.Jobs) != 2 || db.Jobs[0].Start != day+3600 || db.Jobs[1].Start != 2*day+3600 {
		t.Fatalf("want both games at their first airing, got %d recordings", len(db.Jobs))
	}
	for _, j := range db.Jobs {
		j.Status = "done"
	}
	expandRules(db, map[string][]program{"4.1": {game(2*day, 3*day), game(3*day, 3*day+4*3600)}}, time.Unix(3*day, 0))
	if len(db.Jobs) != 3 || db.Jobs[2].Start != 3*day+4*3600 {
		t.Fatalf("want the third game and no rerun of the second, got %d recordings", len(db.Jobs))
	}
}

// An episode shown more than once is recorded the first time, on the lower channel when two show it at once.
func TestFirstAiringIsPlanned(t *testing.T) {
	now := time.Unix(10000, 0)
	for _, s := range []show{
		{Title: "Made Up", SeriesID: "S1", EpisodeNumber: "S01E05"},
		{Title: "Made Up", SeriesID: "S1", Filter: []string{"Movies"}}, // a movie has no episode, it is one
	} {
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
}

// A rule does not record again what someone deleted: the show still on, or a rerun of the episode.
func TestDeletedStaysDeleted(t *testing.T) {
	d, now := testDVR(t), time.Now()
	ep := func(n string) show { return show{Title: "Made Up", SeriesID: "S1", EpisodeNumber: n} }
	news := show{Title: "News"}
	old, soon := now.Unix()-7200, now.Unix()+7200
	guide := map[string][]program{"5.1": {
		{show: news, Start: now.Unix() - 60, End: now.Unix() + 600},
		{show: ep("S01E01"), Start: soon, End: soon + 1800},
		{show: ep("S01E02"), Start: soon + 1800, End: soon + 3600},
	}}
	d.store.update(func(db *dvrDB) {
		db.Rules = []*rule{{ID: "r", Kind: "series", SeriesID: "S1"}, {ID: "n", Kind: "keyword", Title: "news"}}
		db.Jobs = []*job{
			{ID: "seen", Channel: "5.1", Status: "done", File: "a.mkv", Start: old, End: old + 1800, show: ep("S01E01")},
			{ID: "broken", Channel: "5.1", Status: "failed", Start: old, End: old + 1800, show: ep("S01E02")},
			{ID: "on", Channel: "5.1", Status: "processing", Start: now.Unix() - 60, End: now.Unix() + 600, show: news},
		}
	})
	for _, id := range []string{"seen", "broken", "on"} {
		if err := d.deleteRecording(id); err != nil {
			t.Fatal(err)
		}
	}
	d.store.update(func(db *dvrDB) {
		expandRules(db, guide, now)
		got := ""
		for _, j := range db.Jobs {
			if got += j.Title + j.EpisodeNumber + " " + j.Status + ", "; j.File != "" {
				t.Errorf("%s still names a file", j.ID)
			}
		}
		if want := "Made UpS01E01 deleted, News deleted, Made UpS01E02 scheduled, "; got != want {
			t.Errorf("list: %s\nwant: %s", got, want)
		}
		if db.Jobs = dropOld(db.Jobs, now.Add(91*24*time.Hour)); len(db.Jobs) != 1 {
			t.Errorf("%d entries after 91 days, want only the planned one", len(db.Jobs))
		}
	})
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
