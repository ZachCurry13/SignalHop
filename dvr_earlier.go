package main

import (
	"context"
	"log"
	"time"
)

// showAt is the guide's show on a channel at a time; the guide reaches back about an hour.
func (d *dvr) showAt(channel string, at int64) (title string, start int64) {
	for _, p := range d.g.upcoming()[channel] {
		if p.Start <= at && p.End > at {
			return p.Title, p.Start
		}
	}
	return "", 0
}

// saveEarlier saves what was already watched, from the rewind buffer, as a clip next to
// the recording that starts now. Seconds < 0 means back to the start of the show on now.
// It runs in the background, so a failure is told in the Recordings list. The buffer's
// oldest minute is left alone, as it is being pruned.
func (d *dvr) saveEarlier(session, channel string, seconds int) {
	s := d.m.get(session)
	if s == nil || s.channel != channel {
		return
	}
	now := time.Now().Unix()
	title, start := d.showAt(channel, now)
	from := float64(seconds)
	if seconds < 0 {
		from = float64(maxClip) // no guide: the last half hour
		if start > 0 {
			from = float64(now - start)
		}
	}
	from = min(from, float64(max(s.keep-60, 60)))
	if title == "" {
		title = "Channel " + channel
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		title += " (earlier part)"
		if _, err := d.clipLive(ctx, s, from, 0, title); err != nil {
			log.Printf("earlier part of %s: %v", channel, err)
			saveIgnoringDamage(d.store.update(func(db *dvrDB) {
				db.Jobs = append(db.Jobs, &job{ID: newJobID(), Channel: channel, Start: now - int64(from), End: now,
					show: show{Title: title}, Status: "failed", Error: "Not saved: " + err.Error() + "."})
			}))
		}
	}()
}
