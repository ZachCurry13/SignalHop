package main

import "sort"

// markConflicts flags scheduled jobs that overlap more recordings than there are tuners.
// Recordings under way come first, then higher-priority rules, then earlier starts.
func markConflicts(db *dvrDB, tuners int) {
	prio := map[string]int{}
	for _, r := range db.Rules {
		prio[r.ID] = r.Priority
	}
	var live []*job
	for _, j := range db.Jobs {
		j.Conflict = false
		if j.Status == "scheduled" || j.Status == "recording" {
			live = append(live, j)
		}
	}
	sort.SliceStable(live, func(a, b int) bool {
		x, y := live[a], live[b]
		if (x.Status == "recording") != (y.Status == "recording") {
			return x.Status == "recording"
		}
		if prio[x.Rule] != prio[y.Rule] {
			return prio[x.Rule] > prio[y.Rule]
		}
		return x.Start < y.Start
	})
	var kept []*job
	for _, j := range live {
		if j.Status == "scheduled" && busiest(kept, j) >= tuners {
			j.Conflict = true
			continue
		}
		kept = append(kept, j)
	}
}

// busiest is the most tuners the kept jobs use at once while j runs. Recordings of one
// channel share a tuner, so j's own channel does not count and another counts once.
func busiest(kept []*job, j *job) int {
	most := 0
	for _, t := range kept {
		at := max(t.Start, j.Start)
		if at >= j.End || t.End <= j.Start {
			continue
		}
		on := map[string]bool{}
		for _, o := range kept {
			if o.Channel != j.Channel && o.Start <= at && o.End > at {
				on[o.Channel] = true
			}
		}
		most = max(most, len(on))
	}
	return most
}
