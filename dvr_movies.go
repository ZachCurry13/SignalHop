package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

// moviesPrefix marks a recording saved in the separate movies folder, so movies
// saved earlier in the recordings folder's own Movies/ still resolve.
const moviesPrefix = "@movies/"

// useMovies turns on the movies folder only when one is mounted there: an empty
// folder inside the container would lose every movie at the next update.
func (d *dvr) useMovies(dir string) {
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return
	}
	if err := writable(dir); err != nil {
		log.Printf("Movies go to the recordings folder: %s is not writable by uid %d gid %d (%v).", dir, os.Getuid(), os.Getgid(), err)
		return
	}
	d.movies = dir
	log.Printf("Recorded movies are saved in %s.", dir)
}

// split gives the folder a saved recording path is relative to, and the rest of it.
func (d *dvr) split(rel string) (root, rest string) {
	if r, ok := strings.CutPrefix(rel, moviesPrefix); ok && d.movies != "" {
		return d.movies, r
	}
	return d.dir, rel
}

// abs is a saved recording path as a full path.
func (d *dvr) abs(rel string) string {
	root, r := d.split(rel)
	return filepath.Join(root, r)
}

// place chooses where a finished recording goes: the folder, its path there, and the
// path to save in the job.
func (d *dvr) place(j *job) (root, rel, saved string) {
	root, rel = d.dir, libraryPath(j)
	if r, ok := strings.CutPrefix(rel, "Movies"+string(filepath.Separator)); ok && d.movies != "" {
		root, rel = d.movies, r
	}
	rel = freeName(root, existingShow(root, rel))
	if root == d.movies {
		return root, rel, moviesPrefix + rel
	}
	return root, rel, rel
}
