package main

import (
	"context"
	"log"
	"time"
)

const scheduleAhead = 48 * time.Hour // as far as the free guide reaches

var startedAt = time.Now() // this process; tells "was not running" from "found no tuner"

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
	plan := d.planner(now)
	var due []job
	var dueAfter []int
	var missed []job
	var cut []string // stopped by a restart and never taken up again
	var soonest *job
	saveIgnoringDamage(d.store.update(func(db *dvrDB) {
		plan(db)
		db.Jobs = dropOld(db.Jobs, now)
		for _, j := range db.Jobs {
			if j.Status != "scheduled" {
				continue
			}
			before, after := db.pads(j)
			from, to := j.Start-int64(before)*60, j.End+int64(after)*60
			switch {
			case now.Unix() >= to && j.Raw != "": // its first part is there: keep that
				j.Status = "processing"
				cut = append(cut, j.ID)
			case now.Unix() >= to:
				j.Status, j.Error = "missed", "SignalHop was not running at the time."
				if startedAt.Unix() < from {
					j.Error = "No tuner was found at the time."
				}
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
	for _, id := range cut {
		d.queue <- id
	}
	for _, j := range missed { // also right after a start, when no tuner has been found yet
		d.alert(alertMissed, "recording missed", j.Title+" ("+j.Channel+"). "+j.Error)
	}
	if d.dev.current() == nil {
		return // no tuner yet (start-up): due shows start on the next pass, once one is found
	}
	for i, j := range due {
		d.startRecording(j, dueAfter[i])
	}
	d.warnSoon(soonest)
}

// warnSoon names the live stream a recording will stop, so its viewer gets a minute's notice.
// None stops when the recording can share a tuner or take one that is only kept ready.
func (d *dvr) warnSoon(j *job) {
	var n *soonNotice
	if j != nil && !d.m.hub.has(j.Channel) && !d.m.anyReady() {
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

// planner returns the update that plans what the rules ask for and marks what will not get a tuner.
func (d *dvr) planner(now time.Time) func(*dvrDB) {
	guide, tuners := d.g.upcoming(), 2
	if t := d.dev.current(); t != nil && t.Tuners > 0 {
		tuners = t.Tuners
	}
	return func(db *dvrDB) {
		expandRules(db, guide, now)
		markConflicts(db, tuners)
	}
}

// expandRules adds the shows that rules ask for to the job list.
func expandRules(db *dvrDB, guide map[string][]program, now time.Time) {
	followGuide(db, guide)
	have := map[string]bool{}    // channel@start
	episode := map[string]bool{} // series/episode already recorded or planned
	for _, j := range db.Jobs {
		if j.clip() {
			continue
		}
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
	// The first airing goes first, so a repeat on another channel never takes its place.
	addShows := func(r *rule, want func(ch string, p program) bool) {
		for _, a := range airings(guide, now, want) {
			add(&job{Channel: a.Channel, Start: a.Start, End: a.End, show: a.show, Rule: r.ID})
		}
	}
	horizon := now.Add(scheduleAhead).Unix()
	for _, r := range db.Rules {
		switch r.Kind {
		case "series":
			addShows(r, func(ch string, p program) bool {
				return p.SeriesID == r.SeriesID && (r.Channel == "" || ch == r.Channel) && (!r.NewOnly || p.First)
			})
		case "keyword":
			addShows(r, func(_ string, p program) bool { return p.Start <= horizon && keywordMatch(r, p.show) })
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
	case s.SeriesID != "" && s.movie(): // a movie is its own only episode
		return s.SeriesID
	case s.SeriesID != "" && s.EpisodeNumber != "":
		return s.SeriesID + "/" + s.EpisodeNumber
	case s.SeriesID != "" && s.EpisodeTitle != "":
		// With the air date, which a rerun keeps: a team's next game against the same team has the same title.
		return s.SeriesID + "/" + s.EpisodeTitle + "/" + itoa64(s.Airdate)
	}
	return ""
}

// occurrences lists a time rule's starts between from and until, keeping the
// local wall-clock time across daylight-saving changes.
func occurrences(r *rule, from time.Time, until int64) []int64 {
	var out []int64
	t := time.Unix(r.Start, 0)
	if days := int(from.Sub(t).Hours()/24) - 1; days > 7 && r.Repeat != "once" { // an old rule: skip to near from, by whole weeks
		t = t.AddDate(0, 0, days-days%7)
	}
	for t.Unix() <= until {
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

// dropOld forgets plans that never became recordings, a week after they passed.
func dropOld(jobs []*job, now time.Time) []*job {
	out := jobs[:0]
	for _, j := range jobs {
		gone := j.Status == "cancelled" || j.Status == "missed" || (j.Status == "failed" && j.Raw == "")
		if (gone && now.Unix()-j.End > 7*24*3600) || ((j.Status == "cleaned" || j.Status == "deleted") && now.Unix()-j.End > 90*24*3600) {
			log.Printf("DVR: forgetting %s (%s)", j.Title, j.Status)
			continue
		}
		out = append(out, j)
	}
	return out
}

func itoa64(n int64) string { return time.Unix(n, 0).UTC().Format("20060102150405") }
