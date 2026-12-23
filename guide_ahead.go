package main

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

// upcoming returns about two days of shows for scheduling. The free guide service
// answers in pages of a little over four hours and refuses starts more than about two days ahead.
func (g *guide) upcoming() map[string][]program {
	t := g.dev.current()
	if t == nil {
		return nil
	}
	g.longMu.Lock()
	defer g.longMu.Unlock()
	if g.longHost == t.Host && time.Since(g.longAt) < longTTL {
		return g.long
	}
	g.longAt, g.longHost = time.Now(), t.Host
	all := map[string][]program{}
	seen := map[string]bool{}
	now := time.Now().Unix()
	// shortcut: the page length was measured, measure again if a channel's guide has holes.
	for ahead := int64(0); ahead <= 44; ahead += 4 {
		if time.Since(g.longAt) > 30*time.Second {
			log.Print("guide (scheduling): slow, the later hours come with the next refresh")
			break // a recording may be waiting for this
		}
		start := int64(0)
		if ahead > 0 {
			start = now + ahead*3600
		}
		page, err := g.fetch(t.Host, start)
		if err != nil {
			log.Printf("guide (scheduling, +%dh): %v", ahead, err)
			if ahead == 0 || os.IsTimeout(err) || strings.Contains(err.Error(), "Timeout") {
				break // after one timeout, treat the service as unreachable
			}
			continue
		}
		for num, list := range page {
			for _, p := range list {
				if key := num + "@" + strconv.FormatInt(p.Start, 10); !seen[key] {
					seen[key] = true
					all[num] = append(all[num], p)
				}
			}
		}
	}
	if len(all) == 0 { // the internet may not be up yet right after a start
		g.longAt = g.longAt.Add(retryIn(g.longMiss, longTTL) - longTTL)
		g.longMiss++
	} else {
		g.longMiss = 0
	}
	if len(all) > 0 || g.long == nil {
		g.long = all // a failed refresh keeps the last good guide
	}
	return g.long
}

// lookup finds the show on a channel that starts at start.
func (g *guide) lookup(channel string, start int64) (program, bool) {
	for _, p := range g.upcoming()[channel] {
		if p.Start == start {
			return p, true
		}
	}
	return program{}, false
}
