package main

import (
	"cmp"
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

// deleteRecording removes a recording's files and its entry. One still being made is
// stopped first, and so is its conversion.
func (d *dvr) deleteRecording(id string) error {
	d.stopRecording(id)
	saveIgnoringDamage(d.store.update(func(db *dvrDB) {
		if j := db.job(id); j != nil && j.Status == "processing" { // the worker skips it from now on
			j.Status, j.Error = "failed", "Converting was stopped to delete this."
		}
	}))
	if !d.stopConverting(id) {
		return errors.New("this recording is being moved to the library; try again in a minute")
	}
	var kept error
	err := d.store.update(func(db *dvrDB) {
		db.Jobs = slices.DeleteFunc(db.Jobs, func(j *job) bool {
			if j.ID != id {
				return false
			}
			kept = d.removeFiles(j)
			return kept == nil
		})
	})
	return cmp.Or(kept, err)
}

// inside reports whether rel stays within root (no "..", not absolute).
func inside(root, rel string) bool {
	p, err := filepath.Rel(root, filepath.Join(root, rel))
	return err == nil && !filepath.IsAbs(rel) && p != ".." && !strings.HasPrefix(p, ".."+string(filepath.Separator))
}
