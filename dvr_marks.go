package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Intros and credits: the stretch of sound an episode shares with an earlier
// episode of the same show, near the scheduled start (the theme) or the
// scheduled end (the end music). Only the scheduled times are searched, so the
// show before or after, caught by the padding, is never taken for this one.

const (
	introLook   = 600.0 // seconds after the scheduled start
	creditsLook = 360.0 // seconds before the scheduled end
)

type span struct{ from, dur float64 } // a searched stretch of a file

// windows gives where to look for the intro and the credits in a recording's file.
func windows(j *job) (intro, credits span) {
	start := float64(max(0, j.Start-j.Began))
	end := float64(j.End - j.Began)
	return span{start, introLook}, span{max(start, end-creditsLook), creditsLook + 15}
}

// earlierEpisode finds a saved episode of the same show to compare with.
func earlierEpisode(db *dvrDB, j *job) *job {
	var best *job
	for _, o := range db.Jobs {
		same := (j.SeriesID != "" && o.SeriesID == j.SeriesID) || (j.SeriesID == "" && o.Title == j.Title)
		if !same || o.ID == j.ID || o.Status != "done" || o.File == "" || o.Cut || o.Began == 0 ||
			(o.EpisodeNumber != "" && o.EpisodeNumber == j.EpisodeNumber) {
			continue
		}
		if best == nil || o.Start > best.Start {
			best = o
		}
	}
	return best
}

// shared fingerprints the same stretch of two files and returns where they sound
// alike, in seconds of each file, when it lasts between short and long seconds.
func shared(ctx context.Context, a string, wa span, b string, wb span, short, long float64, ads ...[][2]float64) (ina, inb []float64) {
	pa, err := audioPrint(ctx, a, wa.from, wa.dur)
	if err != nil {
		return nil, nil
	}
	pb, err := audioPrint(ctx, b, wb.from, wb.dur)
	if err != nil {
		return nil, nil
	}
	atA, atB, n := sharedRun(pa, pb)
	secs := float64(n) * printStep
	if secs < short || secs > long {
		return nil, nil
	}
	ina = []float64{wa.from + float64(atA)*printStep, wa.from + float64(atA)*printStep + secs}
	inb = []float64{wb.from + float64(atB)*printStep, wb.from + float64(atB)*printStep + secs}
	for i, m := range [][]float64{ina, inb} { // an ad that aired in both is not the show's
		if i < len(ads) && overlapsAd(m, ads[i]) {
			return nil, nil
		}
	}
	return ina, inb
}

func overlapsAd(m []float64, ads [][2]float64) bool {
	for _, a := range ads {
		if m[0] < a[1] && a[0] < m[1] {
			return true
		}
	}
	return false
}

// markEpisode finds the intro and credits of a finished recording (raw, its
// broadcast file), and gives the earlier episode it was compared with its own.
func (d *dvr) markEpisode(ctx context.Context, j *job, raw string, ads [][2]float64) (intro, credits []float64) {
	if j.movie() {
		return nil, nil
	}
	var o job
	d.store.read(func(db *dvrDB) {
		if e := earlierEpisode(db, j); e != nil {
			o = *e
		}
	})
	if o.ID == "" {
		return nil, nil
	}
	other := filepath.Join(d.dir, o.File)
	ji, jc := windows(j)
	oi, oc := windows(&o)
	intro, oIntro := shared(ctx, raw, ji, other, oi, 8, 150, ads, o.Ads)
	credits, oCredits := shared(ctx, raw, jc, other, oc, 15, 240, ads, o.Ads)
	log.Printf("recording %s: compared with %s: intro %v, credits %v", j.ID, o.ID, intro != nil, credits != nil)
	if (oIntro != nil && o.Intro == nil) || (oCredits != nil && o.Credits == nil) {
		saveIgnoringDamage(d.store.update(func(db *dvrDB) {
			if x := db.job(o.ID); x != nil {
				if x.Intro == nil {
					x.Intro = oIntro
				}
				if x.Credits == nil {
					x.Credits = oCredits
				}
				o = *x
			}
		}))
		writeEDL(other, o.Ads, o.Intro, o.Credits)
	}
	return intro, credits
}

type mark struct {
	from, to float64
	title    string
}

func marksOf(ads [][2]float64, intro, credits []float64) []mark {
	var ms []mark
	for _, a := range ads {
		ms = append(ms, mark{a[0], a[1], "Ad break"})
	}
	if len(intro) == 2 {
		ms = append(ms, mark{intro[0], intro[1], "Intro"})
	}
	if len(credits) == 2 {
		ms = append(ms, mark{credits[0], credits[1], "Credits"})
	}
	sort.Slice(ms, func(i, k int) bool { return ms[i].from < ms[k].from })
	return ms
}

// writeEDL saves the marks beside a library file for Kodi and Jellyfin:
// ads as commercial breaks (3), intro and credits as scene markers (2).
func writeEDL(video string, ads [][2]float64, intro, credits []float64) {
	ms := marksOf(ads, intro, credits)
	path := strings.TrimSuffix(video, filepath.Ext(video)) + ".edl"
	if len(ms) == 0 {
		return
	}
	var b strings.Builder
	for _, m := range ms {
		kind := 2
		if m.title == "Ad break" {
			kind = 3
		}
		fmt.Fprintf(&b, "%.2f\t%.2f\t%d\n", m.from, m.to, kind)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o666); err != nil {
		log.Printf("cannot save %s: %v", path, err)
	}
}

// chapters writes an ffmpeg chapter file: the marks, and "Show" between them.
func chapters(path string, length float64, ms []mark) error {
	var b strings.Builder
	b.WriteString(";FFMETADATA1\n")
	at := 0.0
	add := func(from, to float64, title string) {
		if to-from >= 1 {
			fmt.Fprintf(&b, "[CHAPTER]\nTIMEBASE=1/1000\nSTART=%d\nEND=%d\ntitle=%s\n", int64(from*1000), int64(to*1000), title)
		}
	}
	for _, m := range ms {
		if m.from < at {
			continue // overlaps the previous mark
		}
		add(at, m.from, "Show")
		add(m.from, min(m.to, length), m.title)
		at = min(m.to, length)
	}
	add(at, length, "Show")
	return os.WriteFile(path, []byte(b.String()), 0o600)
}
