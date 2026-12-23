package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
)

var (
	badNameChars = regexp.MustCompile(`[/\\:*?"<>|]+`)
	spaces       = regexp.MustCompile(`\s+`)
	episodeRe    = regexp.MustCompile(`^S(\d{1,3})E(\d{1,4})$`)
	idTag        = regexp.MustCompile(`(?i)\s*[{\[](tmdb|tvdb|imdb)[-=][^}\]]*[}\]]$`)
)

// existingShow puts a recording in the library's own folder for the show, such as
// "Arthur {tmdb-2153}", when there is one, so the media server keeps its match.
func existingShow(root, rel string) string {
	show, rest, ok := strings.Cut(rel, string(filepath.Separator))
	if !ok || show == "Movies" {
		return rel
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return rel
	}
	for _, e := range entries {
		if e.IsDir() && idTag.MatchString(e.Name()) && strings.EqualFold(idTag.ReplaceAllString(e.Name(), ""), show) {
			return filepath.Join(e.Name(), rest)
		}
	}
	return rel
}

// cleanName makes guide or user text safe as one file or folder name.
// Guide titles come from an outside service, so this runs on every name used on disk.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = badNameChars.ReplaceAllString(s, " ")
	s = strings.Trim(spaces.ReplaceAllString(s, " "), " .")
	if r := []rune(s); len(r) > 100 {
		s = strings.TrimRight(string(r[:100]), " .")
	}
	if s == "" {
		return "Recording"
	}
	return s
}

// libraryPath names a recording the way media servers such as Plex and Jellyfin expect:
//
//	Show/Season 01/Show - S01E16 - Episode Title.mkv     (episode numbers known)
//	Show/Season 2026/Show - 2026-12-10 - Title.mkv       (news, sports: by date)
//	Movies/Title (1999)/Title (1999).mkv                 (movies; the guide has no year for those from before 1970)
func libraryPath(j *job) string {
	name := cleanName(j.Title)
	start := time.Unix(j.Start, 0)
	if j.movie() {
		base := name
		if j.Airdate > 0 {
			base = fmt.Sprintf("%s (%d)", name, time.Unix(j.Airdate, 0).UTC().Year())
		}
		return filepath.Join("Movies", base, base+".mkv")
	}
	if m := episodeRe.FindStringSubmatch(j.EpisodeNumber); m != nil {
		file := fmt.Sprintf("%s - S%sE%s", name, pad2(m[1]), pad2(m[2]))
		if j.EpisodeTitle != "" {
			file += " - " + cleanName(j.EpisodeTitle)
		}
		return filepath.Join(name, "Season "+pad2(m[1]), file+".mkv")
	}
	day := start
	if j.Airdate > 0 && j.EpisodeNumber+j.EpisodeTitle != "" { // the day it first aired, which media servers go by; without either it is the series' first
		day = time.Unix(j.Airdate, 0).UTC()
	}
	file := fmt.Sprintf("%s - %s", name, day.Format("2006-01-02"))
	if j.EpisodeTitle != "" {
		file += " - " + cleanName(j.EpisodeTitle)
	} else {
		file += " - " + start.Format("15.04") // two airings on one day stay apart
	}
	return filepath.Join(name, fmt.Sprintf("Season %d", day.Year()), file+".mkv")
}

// pad2 writes a season or episode number with at least two digits: "1" and "001" become "01".
func pad2(n string) string {
	n = strings.TrimLeft(n, "0")
	if len(n) < 2 {
		n = strings.Repeat("0", 2-len(n)) + n
	}
	return n
}
