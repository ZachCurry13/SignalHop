package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExistingShow(t *testing.T) {
	root := ramDir(t)
	for _, d := range []string{"Arthur {tmdb-2153}", "Firefly [tvdb=78874]", "Nature"} {
		os.Mkdir(filepath.Join(root, d), 0o755)
	}
	for in, want := range map[string]string{
		"Arthur/Season 25/Arthur - S25E01.mkv":   "Arthur {tmdb-2153}/Season 25/Arthur - S25E01.mkv",
		"firefly/Season 01/Firefly - S01E01.mkv": "Firefly [tvdb=78874]/Season 01/Firefly - S01E01.mkv",
		"Nature/Season 43/Nature - S43E05.mkv":   "Nature/Season 43/Nature - S43E05.mkv",
		"Movies/Up (2009)/Up (2009).mkv":         "Movies/Up (2009)/Up (2009).mkv",
		"Arthurs/Season 01/x.mkv":                "Arthurs/Season 01/x.mkv",
	} {
		if got := existingShow(root, filepath.FromSlash(in)); got != filepath.FromSlash(want) {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestLibraryFolders(t *testing.T) {
	d := &dvr{dir: ramDir(t)}
	for _, f := range []string{"tv/Arthur {tmdb-2153}", "movies/2 Fast 2 Furious (2003) {tmdb-584}"} {
		os.MkdirAll(filepath.Join(d.dir, f), 0o755)
	}
	os.Symlink("/", filepath.Join(d.dir, "escape"))
	movie := &job{Start: time.Now().Unix()}
	movie.Title, movie.Airdate, movie.Filter = "2 Fast 2 Furious", time.Date(2003, 6, 6, 0, 0, 0, 0, time.UTC).Unix(), []string{"Movies"}
	ep := &job{Start: time.Now().Unix()}
	ep.Title, ep.EpisodeNumber = "Arthur", "S25E01"

	if _, saved := d.place(movie, dvrSettings{}); saved != filepath.Join("Movies", "2 Fast 2 Furious (2003)", "2 Fast 2 Furious (2003).mkv") {
		t.Fatalf("old layout: %s", saved)
	}
	set := dvrSettings{TVFolder: "tv", MovieFolder: "movies"}
	if final, saved := d.place(movie, set); saved != filepath.Join("movies", "2 Fast 2 Furious (2003) {tmdb-584}", "2 Fast 2 Furious (2003).mkv") || final != filepath.Join(d.dir, saved) {
		t.Fatalf("movie: %s", saved)
	}
	if _, saved := d.place(ep, set); saved != filepath.Join("tv", "Arthur {tmdb-2153}", "Season 25", "Arthur - S25E01.mkv") {
		t.Fatalf("episode: %s", saved)
	}
	for in, ok := range map[string]bool{"": true, "/": true, "tv": true, "../tv": true, "tv/../movies": true, "missing": false, "escape": false, "escape/etc": false} {
		if _, err := d.folderIn(in); (err == nil) != ok {
			t.Errorf("folderIn(%q): %v", in, err)
		}
	}
	if n, _ := countVideos(context.Background(), d.dir, 100); n != 0 {
		t.Errorf("counted %d videos in empty folders", n)
	}
}
