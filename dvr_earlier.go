package main

import (
	"context"
	"log"
	"time"
)

// showNow is the guide's show on a channel right now.
func (d *dvr) showNow(channel string) (title string, start int64) {
	now := time.Now().Unix()
	for _, p := range d.g.upcoming()[channel] {
		if p.Start <= now && p.End > now {
			return p.Title, p.Start
		}
	}
	return "", 0
}

// saveEarlier saves what was already watched, from the rewind buffer, as a clip next to
// the recording that starts now. Seconds < 0 means back to the start of the show on now.
// It runs in the background; the buffer's oldest minute is left alone, as it is being pruned.
func (d *dvr) saveEarlier(session, channel string, seconds int) {
	s := d.m.get(session)
	if s == nil || s.channel != channel {
		return
	}
	title, start := d.showNow(channel)
	from := float64(seconds)
	if seconds < 0 {
		from = float64(maxClip)
		if start > 0 {
			from = float64(time.Now().Unix() - start)
		}
	}
	from = min(from, float64(maxClip), float64(max(s.keep-60, 60)))
	if title == "" {
		title = "Channel " + channel
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if _, err := d.clipLive(ctx, s, from, 0, title+" (earlier part)"); err != nil {
			log.Printf("earlier part of %s: %v", channel, err)
		}
	}()
}
