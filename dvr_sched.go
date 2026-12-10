package main

import (
	"context"
	"log"
	"sort"
	"time"
)

const scheduleAhead = 48 * time.Hour // as far as the free guide reaches

// loop starts recordings on time and keeps the upcoming list in step with the rules.
func (d *dvr) loop(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for n := 0; ; n++ {
		d.tick(time.Now())
		if n%40 == 0 { // every 10 minutes
			d.cleanup(time.Now())
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (d *dvr) tick(now time.Time) {
	d.tickMu.Lock()
	defer d.tickMu.Unlock()
	guide := d.g.upcoming()
	tuners := 2
	if t := d.dev.current(); t != nil && t.Tuners > 0 {
		tuners = t.Tuners
	}
	var due []job
	var dueAfter []int
	var missed []job
	var soonest *job
	saveIgnoringDamage(d.store.update(func(db *dvrDB) {
		expandRules(db, guide, now)
		markConflicts(db, tuners)
		db.Jobs = dropOld(db.Jobs, now)
		for _, j := range db.Jobs {
			if j.Status != "scheduled" {
				continue
			}
			before, after := db.pads(j)
			from, to := j.Start-int64(before)*60, j.End+int64(after)*60
			switch {
			case now.Unix() >= to:
				j.Status, j.Error = "missed", "SignalHop was not running at the time."
				missed = append(missed, *j)
			case now.Unix() >= from:
				due = append(due, *j)
				dueAfter = append(dueAfter, after)
			case from-now.Unix() <= 75 && (soonest == nil || j.Start < soonest.Start):
				c := *j
				soonest = &c
			}
		}
	}))
	if d.dev.current() == nil {
		return // no tuner yet (start-up): due shows start on the next pass, once one is found
	}
	for i, j := range due {
		d.startRecording(j, dueAfter[i])
	}
	for _, j := range missed {
		d.alert(alertMissed, "recording missed", j.Title+" ("+j.Channel+"). "+j.Error)
	}
	d.warnSoon(soonest)
}

// warnSoon names the live stream a recording will stop, so its viewer gets a minute's notice.
func (d *dvr) warnSoon(j *job) {
	var n *soonNotice
	if j != nil {
		if rep, err := d.dev.status(); err == nil && rep.InUse >= rep.Total {
			if ch := d.m.hub.nextTakeOver(); ch != "" {
				n = &soonNotice{Title: j.Title, At: j.Start, Channel: ch}
			}
		}
	}
	d.mu.Lock()
	d.soon = n
	d.mu.Unlock()
}

// expandRules adds the shows that rules ask for to the job list.
func expandRules(db *dvrDB, guide map[string][]program, now time.Time) {
	have := map[string]bool{}    // channel@start
	episode := map[string]bool{} // series/episode already recorded or planned
	for _, j := range db.Jobs {
		have[j.Channel+"@"+itoa64(j.Start)] = true
		if k := episodeKey(j.show); k != "" && j.Status != "failed" && j.Status != "missed" {
			episode[k] = true
		}
	}
	add := func(j *job) {
		key := j.Channel + "@" + itoa64(j.Start)
		if have[key] {
			return
		}
		if k := episodeKey(j.show); k != "" {
			if episode[k] {
				return
			}
			episode[k] = true
		}
		have[key] = true
		j.ID, j.Status = newJobID(), "scheduled"
		db.Jobs = append(db.Jobs, j)
	}
	horizon := now.Add(scheduleAhead).Unix()
	for _, r := range db.Rules {
		switch r.Kind {
		case "series":
			for ch, list := range guide {
				if r.Channel != "" && ch != r.Channel {
					continue
				}
				for _, p := range list {
					if p.SeriesID == r.SeriesID && p.End > now.Unix() && (!r.NewOnly || p.First) {
						add(&job{Channel: ch, Start: p.Start, End: p.End, show: p.show, Rule: r.ID})
					}
				}
			}
		case "time":
			for _, start := range occurrences(r, now.Add(-time.Duration(r.Minutes)*time.Minute), horizon) {
				add(&job{Channel: r.Channel, Start: start, End: start + int64(r.Minutes)*60, show: show{Title: r.Title}, Rule: r.ID})
			}
		}
	}
}

// episodeKey identifies an episode across channels and repeats; "" when unknown.
func episodeKey(s show) string {
	switch {
	case s.SeriesID != "" && s.EpisodeNumber != "":
		return s.SeriesID + "/" + s.EpisodeNumber
	case s.SeriesID != "" && s.EpisodeTitle != "":
		return s.SeriesID + "/" + s.EpisodeTitle
	}
	return ""
}

// occurrences lists a time rule's starts between from and until, keeping the
// local wall-clock time across daylight-saving changes.
func occurrences(r *rule, from time.Time, until int64) []int64 {
	var out []int64
	t := time.Unix(r.Start, 0)
	for i := 0; i < 400 && t.Unix() <= until; i++ {
		wd := t.Weekday()
		if t.After(from) && (r.Repeat != "weekdays" || (wd != time.Saturday && wd != time.Sunday)) {
			out = append(out, t.Unix())
		}
		switch r.Repeat {
		case "daily", "weekdays":
			t = t.AddDate(0, 0, 1)
		case "weekly":
			t = t.AddDate(0, 0, 7)
		default:
			return out
		}
	}
	return out
}

// markConflicts flags scheduled jobs that overlap more recordings than there are tuners.
func markConflicts(db *dvrDB, tuners int) {
	var live []*job
	for _, j := range db.Jobs {
		j.Conflict = false
		if j.Status == "scheduled" || j.Status == "recording" {
			live = append(live, j)
		}
	}
	sort.Slice(live, func(a, b int) bool { return live[a].Start < live[b].Start })
	for i, j := range live {
		busy := 0
		for _, o := range live[:i] {
			if o.End > j.Start && !o.Conflict {
				busy++
			}
		}
		j.Conflict = j.Status == "scheduled" && busy >= tuners
	}
}

// dropOld forgets plans that never became recordings, a week after they passed.
func dropOld(jobs []*job, now time.Time) []*job {
	out := jobs[:0]
	for _, j := range jobs {
		gone := j.Status == "cancelled" || j.Status == "missed" || (j.Status == "failed" && j.Raw == "")
		if (gone && now.Unix()-j.End > 7*24*3600) || (j.Status == "cleaned" && now.Unix()-j.End > 90*24*3600) {
			log.Printf("DVR: forgetting %s (%s)", j.Title, j.Status)
			continue
		}
		out = append(out, j)
	}
	return out
}

func itoa64(n int64) string { return time.Unix(n, 0).UTC().Format("20060102150405") }
