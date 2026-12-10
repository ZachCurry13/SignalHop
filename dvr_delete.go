package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// deleteRecording removes a recording's files and its entry.
func (d *dvr) deleteRecording(id string) error {
	d.stopRecording(id)
	busy := false
	err := d.store.update(func(db *dvrDB) {
		kept := db.Jobs[:0]
		for _, j := range db.Jobs {
			if j.ID != id {
				kept = append(kept, j)
				continue
			}
			if j.Status == "processing" {
				kept = append(kept, j) // being converted; deleting now would race the worker
				busy = true
				continue
			}
			if j.File != "" && inside(d.dir, j.File) {
				os.Remove(filepath.Join(d.dir, j.File))
				os.Remove(filepath.Join(d.dir, strings.TrimSuffix(j.File, ".mkv")+".en.srt"))
			}
			if j.Raw != "" && inside(d.work, j.Raw) {
				os.Remove(filepath.Join(d.work, j.Raw))
			}
		}
		db.Jobs = kept
	})
	if err == nil && busy {
		err = errors.New("this recording is still being converted; delete it when it is done")
	}
	return err
}

// inside reports whether rel stays within root (no "..", not absolute).
func inside(root, rel string) bool {
	p, err := filepath.Rel(root, filepath.Join(root, rel))
	return err == nil && !filepath.IsAbs(rel) && p != ".." && !strings.HasPrefix(p, ".."+string(filepath.Separator))
}
