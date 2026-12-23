package main

import (
	"errors"
	"regexp"
	"time"
)

var seriesIDRe = regexp.MustCompile(`^[A-Za-z0-9]{1,40}$`)

// recordShow plans one show from the guide; start 0 means the show on now.
func (d *dvr) recordShow(channel string, start int64) error {
	if !channelRe.MatchString(channel) || !d.dev.hasChannel(channel) {
		return errors.New("unknown channel")
	}
	now := time.Now().Unix()
	var j *job
	for _, p := range d.g.upcoming()[channel] {
		if (start == 0 && p.Start <= now && p.End > now) || (start != 0 && p.Start == start) {
			j = &job{Channel: channel, Start: p.Start, End: p.End, show: p.show}
		}
	}
	if j == nil && start == 0 { // no guide: record the next hour
		j = &job{Channel: channel, Start: now, End: now + 3600, show: show{Title: "Channel " + channel}}
	}
	if j == nil {
		return errors.New("that show is not in the guide")
	}
	if j.End <= now {
		return errors.New("that show has already ended")
	}
	err := d.store.update(func(db *dvrDB) {
		for _, x := range db.Jobs {
			if x.Channel != j.Channel || x.Start != j.Start {
				continue
			}
			switch {
			case x.Status == "scheduled" || x.Status == "recording":
				return
			case x.Status == "cancelled" || x.Status == "missed" || (x.Status == "failed" && x.Raw == ""):
				x.Status, x.Error = "scheduled", "" // it never became a recording: plan it again
				return
			}
		}
		j.ID, j.Status = newJobID(), "scheduled"
		db.Jobs = append(db.Jobs, j)
	})
	go d.tick(time.Now()) // "record now" starts at once
	return err
}

// addRule checks a series or time rule from the page and saves it.
func (d *dvr) addRule(r rule) error {
	if err := d.checkRule(&r); err != nil {
		return err
	}
	r.ID = newJobID()
	plan := d.planner(time.Now()) // at once, so the answer to the page already has the planned shows
	err := d.store.update(func(db *dvrDB) {
		db.Rules = append(db.Rules, &r)
		plan(db)
	})
	go d.tick(time.Now())
	return err
}

// editRule replaces a rule's choices and replans its upcoming shows; recordings made stay.
func (d *dvr) editRule(id string, r rule) error {
	var old *rule
	d.store.read(func(db *dvrDB) {
		for _, x := range db.Rules {
			if x.ID == id {
				c := *x
				old = &c
			}
		}
	})
	if old == nil {
		return errors.New("that rule no longer exists")
	}
	r.Kind, r.SeriesID = old.Kind, old.SeriesID // a rule keeps what it records
	if r.Kind == "keyword" {
		r.Title, r.SportsOnly = old.Title, old.SportsOnly
	}
	if err := d.checkRule(&r); err != nil {
		return err
	}
	r.ID = id
	plan := d.planner(time.Now())
	err := d.store.update(func(db *dvrDB) {
		for i, x := range db.Rules {
			if x.ID == id {
				db.Rules[i] = &r
			}
		}
		kept := db.Jobs[:0]
		for _, j := range db.Jobs {
			if !(j.Rule == id && j.Status == "scheduled") {
				kept = append(kept, j)
			}
		}
		db.Jobs = kept
		plan(db)
	})
	go d.tick(time.Now())
	return err
}

// checkRule cleans and checks a rule from the page.
func (d *dvr) checkRule(r *rule) error {
	r.Keep = clamp(r.Keep, 0, 100)
	r.Priority = clamp(r.Priority, 0, 2)
	for _, p := range []**int{&r.Before, &r.After} {
		if *p != nil {
			v := clamp(**p, 0, 60)
			*p = &v
		}
	}
	if r.Channel != "" && (!channelRe.MatchString(r.Channel) || !d.dev.hasChannel(r.Channel)) {
		return errors.New("unknown channel")
	}
	switch r.Kind {
	case "series":
		if !seriesIDRe.MatchString(r.SeriesID) {
			return errors.New("bad series id")
		}
		r.Title = ""
		for _, list := range d.g.upcoming() {
			for _, p := range list {
				if p.SeriesID == r.SeriesID {
					r.Title = p.Title // the guide's name, not the page's
				}
			}
		}
		if r.Title == "" {
			return errors.New("that series is not in the guide")
		}
		r.Start, r.Minutes, r.Repeat = 0, 0, ""
	case "time":
		if r.Channel == "" {
			return errors.New("pick a channel")
		}
		if r.Minutes < 1 || r.Minutes > 12*60 {
			return errors.New("length must be 1 minute to 12 hours")
		}
		switch r.Repeat {
		case "once", "daily", "weekdays", "weekly":
		default:
			return errors.New("repeat must be once, daily, weekdays or weekly")
		}
		if r.Repeat == "once" && r.Start+int64(r.Minutes)*60 <= time.Now().Unix() {
			return errors.New("that time has already passed")
		}
		r.Title, r.SeriesID, r.NewOnly = cleanName(userText(r.Title)), "", false
	case "keyword":
		r.Title = cleanName(userText(r.Title))
		if n := len([]rune(r.Title)); n < 3 || n > 40 {
			return errors.New("type 3 to 40 letters to look for")
		}
		r.SeriesID, r.Start, r.Minutes, r.Repeat = "", 0, 0, ""
	default:
		return errors.New("kind must be series, time or keyword")
	}
	return nil
}
