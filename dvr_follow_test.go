package main

import (
	"testing"
	"time"
)

// A station moves, lengthens or drops a show after it was planned: the plan follows.
func TestPlansFollowTheGuide(t *testing.T) {
	now := time.Now()
	at := func(minutes int64) int64 { return now.Unix() + minutes*60 }
	ep := show{Title: "Made Up", SeriesID: "S1", EpisodeNumber: "S01E01"}
	film := show{Title: "A Film", SeriesID: "MV1"}
	other := show{Title: "Special", SeriesID: "S9"}
	db := &dvrDB{
		Rules: []*rule{{ID: "r", Kind: "series", SeriesID: "S1"}, {ID: "t", Kind: "time", Title: "By time", Channel: "5.1", Repeat: "once", Start: at(130), Minutes: 10}},
		Jobs: []*job{
			{ID: "film", Channel: "7.1", Start: at(120), End: at(240), show: film, Status: "scheduled"},
			{ID: "set time", Channel: "5.1", Start: at(130), End: at(140), show: show{Title: "By time"}, Status: "scheduled", Rule: "t"},
			{ID: "far", Channel: "5.1", Start: at(2000), End: at(2060), show: film, Status: "scheduled"},
			{ID: "under way", Channel: "5.1", Start: at(-10), End: at(20), show: film, Status: "recording"},
		},
	}
	check := func(what string, guide map[string][]program, want map[string][2]int64) {
		t.Helper()
		for range 2 { // the second pass must change nothing
			expandRules(db, guide, now)
		}
		got := map[string][2]int64{}
		for _, j := range db.Jobs {
			got[j.Title+" "+j.Channel+" "+j.Status] = [2]int64{(j.Start - now.Unix()) / 60, (j.End - now.Unix()) / 60}
		}
		want["By time 5.1 scheduled"], want["A Film 5.1 scheduled"], want["A Film 5.1 recording"] = [2]int64{130, 140}, [2]int64{2000, 2060}, [2]int64{-10, 20}
		if len(got) != len(want) || len(db.Jobs) != len(want) {
			t.Errorf("%s: %d plans: %v", what, len(db.Jobs), got)
		}
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s: %s is %v, want %v", what, k, got[k], w)
			}
		}
	}
	check("planned", map[string][]program{
		"5.1": {{show: other, Start: at(-30), End: at(60)}, {show: ep, Start: at(60), End: at(120)}, {show: other, Start: at(120), End: at(600)}},
		"7.1": {{show: film, Start: at(120), End: at(240)}},
	}, map[string][2]int64{"Made Up 5.1 scheduled": {60, 120}, "A Film 7.1 scheduled": {120, 240}})
	check("moved", map[string][]program{
		"5.1": {{show: other, Start: at(-30), End: at(90)}, {show: ep, Start: at(90), End: at(150)}, {show: other, Start: at(150), End: at(600)}},
		"7.1": {{show: other, Start: at(60), End: at(150)}, {show: film, Start: at(150), End: at(270)}},
	}, map[string][2]int64{"Made Up 5.1 scheduled": {90, 150}, "A Film 7.1 scheduled": {150, 270}})
	check("longer", map[string][]program{
		"5.1": {{show: other, Start: at(-30), End: at(90)}, {show: ep, Start: at(90), End: at(180)}, {show: other, Start: at(180), End: at(600)}},
		"7.1": {{show: film, Start: at(150), End: at(300)}},
	}, map[string][2]int64{"Made Up 5.1 scheduled": {90, 180}, "A Film 7.1 scheduled": {150, 300}})
	check("gone", map[string][]program{ // the rule's plan goes; what someone picked stays, for whatever is on
		"5.1": {{show: other, Start: at(-30), End: at(600)}},
		"7.1": {{show: other, Start: at(60), End: at(600)}},
	}, map[string][2]int64{"A Film 7.1 scheduled": {150, 300}})
	check("no guide", nil, map[string][2]int64{"A Film 7.1 scheduled": {150, 300}})
}
