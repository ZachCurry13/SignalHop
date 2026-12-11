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
		if j.Status == "scheduled" && busiest(kept, j.Start, j.End) >= tuners {
			j.Conflict = true
			continue
		}
		kept = append(kept, j)
	}
}

// busiest is the most kept jobs running at once between from and to.
func busiest(kept []*job, from, to int64) int {
	most := 0
	for _, t := range kept {
		at := max(t.Start, from)
		if at >= to || t.End <= from {
			continue
		}
		n := 0
		for _, o := range kept {
			if o.Start <= at && o.End > at {
				n++
			}
		}
		most = max(most, n)
	}
	return most
}
