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
			if x.Channel == j.Channel && x.Start == j.Start {
				if x.Status == "cancelled" {
					x.Status = "scheduled"
				}
				j = nil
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
	r.ID = newJobID()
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
	default:
		return errors.New("kind must be series or time")
	}
	err := d.store.update(func(db *dvrDB) { db.Rules = append(db.Rules, &r) })
	go d.tick(time.Now())
	return err
}
