package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLibraryNames(t *testing.T) {
	start := time.Date(2026, 12, 10, 19, 30, 0, 0, time.Local).Unix()
	cases := []struct {
		j    job
		want string
	}{
		{job{Start: start, show: show{Title: "Firefly", EpisodeNumber: "S01E04", EpisodeTitle: "Shindig"}},
			"Firefly/Season 01/Firefly - S01E04 - Shindig.mkv"},
		{job{Start: start, show: show{Title: "Nature", EpisodeNumber: "S42E108"}},
			"Nature/Season 42/Nature - S42E108.mkv"},
		{job{Start: start, show: show{Title: "Evening News"}},
			"Evening News/Season 2026/Evening News - 2026-12-10 - 19.30.mkv"},
		{job{Start: start, show: show{Title: "Big Movie", Filter: []string{"Movies"},
			Airdate: time.Date(1999, 6, 1, 0, 0, 0, 0, time.UTC).Unix()}},
			"Movies/Big Movie (1999)/Big Movie (1999).mkv"},
		{job{Start: start, show: show{Title: "../../etc/passwd: \x07Who?", EpisodeNumber: "S1E2", EpisodeTitle: "a/b"}},
			"etc passwd Who/Season 01/etc passwd Who - S01E02 - a b.mkv"},
	}
	for _, c := range cases {
		if got := libraryPath(&c.j); got != c.want {
			t.Errorf("libraryPath = %q, want %q", got, c.want)
		}
		if !inside("/r", libraryPath(&c.j)) {
			t.Errorf("%q escapes the folder", libraryPath(&c.j))
		}
	}
	if cleanName("  ..  ") != "Recording" {
		t.Error("empty names need a fallback")
	}
}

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

func TestAdBlocks(t *testing.T) {
	// Show until 600 s; a break of 4 ads (30 s each) with a double mark; show; a lone fade at 1500.
	marks := []float64{600, 630, 631, 660, 690, 720, 1500}
	got := adBlocks(marks)
	if len(got) != 1 || got[0] != [2]float64{600, 720} {
		t.Errorf("adBlocks = %v", got)
	}
	log := "[blackdetect @ 0x1] black_start:600.0 black_end:600.4\n[silencedetect @ 0x2] silence_start: 599.9\n" +
		"[silencedetect @ 0x2] silence_end: 600.5 | silence_duration: 0.6\n[blackdetect @ 0x1] black_start:900 black_end:900.5\n"
	if m := breakMarks(strings.NewReader(log)); len(m) != 1 || m[0] != 600.2 {
		t.Errorf("breakMarks = %v (a black moment without silence is not a break)", m)
	}
}

func TestSeriesRulesAndConflicts(t *testing.T) {
	now := time.Now()
	at := func(h int) int64 { return now.Add(time.Duration(h) * time.Hour).Unix() }
	ep := func(n, first string, h int) program {
		return program{Start: at(h), End: at(h) + 1800, show: show{Title: "Show", SeriesID: "S1", EpisodeNumber: n, First: first == "new"}}
	}
	guide := map[string][]program{
		"5.1": {ep("S01E01", "new", 1), ep("S01E01", "rerun", 5), ep("S01E02", "rerun", 9)},
		"5.2": {ep("S01E01", "new", 1)}, // same episode on a second channel
	}
	db := &dvrDB{Rules: []*rule{{ID: "r1", Kind: "series", SeriesID: "S1"}}}
	expandRules(db, guide, now)
	if len(db.Jobs) != 2 {
		t.Fatalf("want each episode once, got %d jobs", len(db.Jobs))
	}
	db2 := &dvrDB{Rules: []*rule{{ID: "r1", Kind: "series", SeriesID: "S1", NewOnly: true}}}
	expandRules(db2, guide, now)
	if len(db2.Jobs) != 1 || !db2.Jobs[0].First {
		t.Errorf("new episodes only: got %d jobs", len(db2.Jobs))
	}
	// Three recordings at once on two tuners: the third is a conflict.
	db3 := &dvrDB{}
	for i, ch := range []string{"2.1", "4.1", "5.1"} {
		db3.Jobs = append(db3.Jobs, &job{ID: fmt.Sprint(i), Channel: ch, Start: at(1), End: at(2), Status: "scheduled"})
	}
	markConflicts(db3, 2)
	if db3.Jobs[0].Conflict || db3.Jobs[1].Conflict || !db3.Jobs[2].Conflict {
		t.Errorf("conflicts = %v %v %v", db3.Jobs[0].Conflict, db3.Jobs[1].Conflict, db3.Jobs[2].Conflict)
	}
}

func TestTimeRuleWeekdays(t *testing.T) {
	sat := time.Date(2026, 12, 12, 21, 0, 0, 0, time.Local) // a Saturday
	r := &rule{Kind: "time", Start: sat.Unix(), Minutes: 30, Repeat: "weekdays"}
	got := occurrences(r, sat.Add(-time.Minute), sat.AddDate(0, 0, 7).Unix())
	if len(got) != 5 {
		t.Fatalf("weekdays in a week = %d, want 5", len(got))
	}
	for _, s := range got {
		if wd := time.Unix(s, 0).Weekday(); wd == time.Saturday || wd == time.Sunday {
			t.Errorf("recorded on %v", wd)
		}
		if time.Unix(s, 0).Hour() != 21 {
			t.Errorf("start moved to %v", time.Unix(s, 0))
		}
	}
}

func TestRewindPlaylist(t *testing.T) {
	dir := ramDir(t)
	var b strings.Builder
	b.WriteString("#EXTM3U\n")
	for n := 94; n < 100; n++ {
		fmt.Fprintf(&b, "#EXTINF:1.000,\nseg%05d.ts\n", n)
	}
	os.WriteFile(filepath.Join(dir, "index.m3u8"), []byte(b.String()), 0o600)
	s := &session{dir: dir, keep: 60}
	live, _ := s.livePlaylist(0)
	if !strings.Contains(string(live), "MEDIA-SEQUENCE:94") || !strings.HasSuffix(string(live), "seg00099.ts\n") {
		t.Errorf("live:\n%s", live)
	}
	back, _ := s.livePlaylist(30)
	if !strings.Contains(string(back), "MEDIA-SEQUENCE:64") || !strings.HasSuffix(string(back), "seg00069.ts\n") {
		t.Errorf("30 s back:\n%s", back)
	}
	far, _ := s.livePlaylist(10000) // beyond the window: the oldest kept chunks
	if !strings.Contains(string(far), "MEDIA-SEQUENCE:40") {
		t.Errorf("far back:\n%s", far)
	}
	for n := 30; n < 100; n++ {
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("seg%05d.ts", n)), nil, 0o600)
	}
	s.ts.pruned = 30
	s.prune()
	if _, err := os.Stat(filepath.Join(dir, "seg00039.ts")); err == nil {
		t.Error("chunk older than the window was kept")
	}
	if _, err := os.Stat(filepath.Join(dir, "seg00040.ts")); err != nil {
		t.Error("chunk inside the window was deleted")
	}
}

func TestExportArgs(t *testing.T) {
	a := strings.Join(exportArgs("in.ts", "out.mkv", "av1", []int{1}, [][2]float64{{10, 70}}, true, false), " ")
	for _, want := range []string{"libsvtav1", "-map 0:1", "select='not(between(t,10.00,70.00))'", "-c:a ac3"} {
		if !strings.Contains(a, want) {
			t.Errorf("AV1 cut args lack %q: %s", want, a)
		}
	}
	if a := strings.Join(exportArgs("in.ts", "out.mkv", "original", []int{1, 2}, nil, false, false), " "); !strings.Contains(a, "-c copy") {
		t.Errorf("original should copy: %s", a)
	}
}

// A recording due right after start-up, before the tuner is found, must wait, not crash.
func TestRecordingWaitsForTuner(t *testing.T) {
	root := ramDir(t)
	dev := &device{}
	m := newManager(root, dev, time.Minute)
	d := openDVR(root, dev, m, &guide{dev: dev})
	if d == nil {
		t.Fatal("recording should be on with a writable folder")
	}
	now := time.Now().Unix()
	d.store.update(func(db *dvrDB) {
		db.Jobs = append(db.Jobs, &job{ID: "0123456789abcdef", Channel: "5.1", Start: now - 60, End: now + 600, Status: "scheduled"})
	})
	d.tick(time.Now())
	d.store.read(func(db *dvrDB) {
		if db.Jobs[0].Status != "scheduled" {
			t.Errorf("status = %s, want it still scheduled", db.Jobs[0].Status)
		}
	})
	if dev.streamURL("5.1") != "" {
		t.Error("no tuner, yet a stream address")
	}
}

func TestGuideSearch(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	p := func(title, ep, series string, start int64) program {
		return program{show: show{Title: title, EpisodeTitle: ep, SeriesID: series}, Start: start, End: start + 1800}
	}
	all := map[string][]program{
		"4.2":  {p("Murder, She Wrote", "Snow White", "S1", 1_003_600), p("Murder, She Wrote", "Jailbird", "S1", 1_000_000), p("Old", "", "", 990_000)},
		"11.1": {p("Murder on the Orient Express", "", "", 1_007_200), p("News", "Murder trial", "N1", 1_010_000)},
	}
	got := searchGuide(all, " MURDER ", now)
	if len(got) != 3 || got[0].Title != "Murder, She Wrote" || len(got[0].Airings) != 2 || got[0].Airings[0].Start != 1_000_000 {
		t.Fatalf("results = %+v", got)
	}
	if got[0].Airings[0].Channel != "4.2" || got[2].Title != "News" {
		t.Errorf("results = %+v", got)
	}
	if len(searchGuide(all, "old", now)) != 0 {
		t.Error("a show that has ended was found")
	}
}

func TestMoviesFolder(t *testing.T) {
	d := &dvr{dir: ramDir(t)}
	movie := &job{Title: "2 Fast 2 Furious", Airdate: time.Date(2003, 6, 6, 0, 0, 0, 0, time.UTC).Unix(), Start: time.Now().Unix()}
	movie.Filter = []string{"Movies"}
	if _, _, saved := d.place(movie); saved != filepath.Join("Movies", "2 Fast 2 Furious (2003)", "2 Fast 2 Furious (2003).mkv") {
		t.Fatalf("without a movies folder: %s", saved)
	}
	movies := ramDir(t)
	os.Mkdir(filepath.Join(movies, "2 Fast 2 Furious (2003) {tmdb-584}"), 0o755)
	d.useMovies(filepath.Join(movies, "missing")) // not mounted: stays off
	if d.movies != "" {
		t.Fatal("used a folder that does not exist")
	}
	d.useMovies(movies)
	root, rel, saved := d.place(movie)
	if root != movies || rel != filepath.Join("2 Fast 2 Furious (2003) {tmdb-584}", "2 Fast 2 Furious (2003).mkv") || !strings.HasPrefix(saved, moviesPrefix) {
		t.Fatalf("got %s %s %s", root, rel, saved)
	}
	if d.abs(saved) != filepath.Join(movies, rel) || d.abs("Movies/Old (1999)/Old (1999).mkv") != filepath.Join(d.dir, "Movies/Old (1999)/Old (1999).mkv") {
		t.Fatal("saved paths resolve to the wrong folder")
	}
}
