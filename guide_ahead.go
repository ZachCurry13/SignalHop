package main

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

// upcoming returns about two days of shows for scheduling. The free guide service
// answers in pages of a few hours and refuses starts more than about two days ahead.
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
	for _, ahead := range []int64{0, 8, 16, 24, 32, 40} {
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
