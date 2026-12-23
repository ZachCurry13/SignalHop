package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// cleanupPlan picks finished recordings to delete, with the reason for each:
// series beyond their "keep newest" count, recordings watched over 30 days ago,
// then the oldest while free space is below the low-space level.
func cleanupPlan(db *dvrDB, free int64, now time.Time) map[string]string {
	del := map[string]string{}
	var done []*job
	for _, j := range db.Jobs {
		if j.Status == "done" && !j.clip() { // a clip was cut on purpose: it stays until someone deletes it
			done = append(done, j)
		}
	}
	sort.Slice(done, func(a, b int) bool { return done[a].Start > done[b].Start }) // newest first
	for _, r := range db.Rules {
		n := 0
		for _, j := range done {
			if j.Rule == r.ID && r.Keep > 0 {
				if n++; n > r.Keep {
					del[j.ID] = fmt.Sprintf("the series keeps only the newest %d", r.Keep)
				}
			}
		}
	}
	if db.Settings.CleanWatched {
		for _, j := range done {
			if j.Watched > 0 && now.Unix()-j.Watched > 30*24*3600 {
				del[j.ID] = "watched over 30 days ago"
			}
		}
	}
	if low := int64(db.Settings.LowSpaceGB) << 30; db.Settings.CleanLow && free >= 0 {
		for _, j := range done {
			if _, ok := del[j.ID]; ok {
				free += j.Size
			}
		}
		for i := len(done) - 1; i >= 0 && free < low; i-- { // oldest first
			if _, ok := del[done[i].ID]; !ok {
				del[done[i].ID] = "free space was low"
				free += done[i].Size
			}
		}
	}
	return del
}

// cleanup deletes what cleanupPlan picks, keeping each entry as "cleaned", and
// warns once a day while space stays low.
func (d *dvr) cleanup(now time.Time) {
	free := d.freeSpace()
	saveIgnoringDamage(d.store.update(func(db *dvrDB) {
		for id, why := range cleanupPlan(db, free, now) {
			j := db.job(id)
			if err := d.removeFiles(j); err != nil {
				log.Printf("cleanup: %s: %v", j.Title, err)
				continue
			}
			free += j.Size
			j.Status, j.Error, j.File, j.Size = "cleaned", "Deleted by cleanup: "+why+".", "", 0
			log.Printf("cleanup: deleted %s (%s)", j.Title, why)
		}
		lowGB := db.Settings.LowSpaceGB
		if free >= 0 && free < int64(lowGB)<<30 && now.Unix()-d.lowAt > 24*3600 { // lowAt is guarded by the store's lock
			d.lowAt = now.Unix()
			note := "Cleanup is off, so nothing was deleted."
			if db.Settings.CleanLow {
				note = "Cleanup found nothing more it may delete."
			}
			d.alert(alertLowSpace, "disk nearly full", fmt.Sprintf("%d GB free, below %d GB. %s", free>>30, lowGB, note))
		}
	}))
}

// removeFiles deletes a recording's library file, captions, marks and kept broadcast file.
// An error means the video is still there, so its entry must stay too.
func (d *dvr) removeFiles(j *job) error {
	if j.File != "" && inside(d.dir, j.File) {
		if err := os.Remove(filepath.Join(d.dir, j.File)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("not deleted: %w", err)
		}
		os.Remove(d.srtPath(*j))
		os.Remove(filepath.Join(d.dir, strings.TrimSuffix(j.File, ".mkv")+".edl"))
	}
	if j.Raw != "" && inside(d.work, j.Raw) {
		if err := os.Remove(filepath.Join(d.work, j.Raw)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("not deleted: %w", err)
		}
		j.Raw = ""
	}
	return nil
}

// alertJob sends an alert naming a recording.
func (d *dvr) alertJob(id string, kind alertKind, title string) {
	var text string
	d.store.read(func(db *dvrDB) {
		if j := db.job(id); j != nil {
			text = fmt.Sprintf("%s (%s), %s. %s", j.Title, j.Channel, time.Unix(j.Start, 0).Format("Mon 3:04 PM"), j.Error)
		}
	})
	if text != "" {
		d.alert(kind, title, strings.TrimSpace(text))
	}
}
