package main

// followGuide keeps the plans in step with a guide that changed. When a station moves,
// swaps or lengthens a show, a rule's plan goes and the rule plans it again where it is
// now; a show picked by hand moves along, up to three hours on its channel.
func followGuide(db *dvrDB, guide map[string][]program) {
	atTimes := map[string]bool{} // rules for a channel at set times, whatever is on
	for _, r := range db.Rules {
		atTimes[r.ID] = r.Kind == "time"
	}
	planned := map[string]bool{}
	for _, j := range db.Jobs {
		planned[j.Channel+"@"+itoa64(j.Start)] = true
	}
	kept := db.Jobs[:0]
	for _, j := range db.Jobs {
		p, known := findNow(guide[j.Channel], j)
		switch {
		case !known || j.Status != "scheduled" || j.Raw != "" || atTimes[j.Rule]:
		case p.Start == j.Start && p.End == j.End && episodeKey(p.show) == episodeKey(j.show):
		case j.Rule != "":
			continue
		case p.End > 0 && (p.Start == j.Start || !planned[j.Channel+"@"+itoa64(p.Start)]):
			j.Start, j.End, j.show = p.Start, p.End, p.show
		}
		kept = append(kept, j)
	}
	db.Jobs = kept
}

// findNow finds a planned show in its channel's list as it is now: the airing nearest to the
// planned time. known is false when the list does not cover that time, so it tells nothing.
func findNow(list []program, j *job) (found program, known bool) {
	nearest := int64(3*3600 + 1)
	for _, p := range list {
		known = known || p.Start <= j.Start && j.Start < p.End
		off := max(p.Start-j.Start, j.Start-p.Start)
		same := p.SeriesID == j.SeriesID && p.Title == j.Title && (off == 0 || episodeKey(p.show) == episodeKey(j.show))
		if same && off < nearest {
			found, nearest = p, off
		}
	}
	return found, known
}
