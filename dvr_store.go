package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// show is what the guide says about a program; it names the library file.
type show struct {
	Title         string   `json:"title"`
	EpisodeTitle  string   `json:"episodeTitle,omitempty"`
	EpisodeNumber string   `json:"episodeNumber,omitempty"` // e.g. S01E16
	SeriesID      string   `json:"seriesId,omitempty"`
	Synopsis      string   `json:"synopsis,omitempty"`
	Airdate       int64    `json:"airdate,omitempty"` // unix seconds of the original air date
	First         bool     `json:"first,omitempty"`   // a new episode
	Filter        []string `json:"filter,omitempty"`  // e.g. Movies, Sports, News
	Image         string   `json:"image,omitempty"`   // the guide's picture (guideImage)
}

func (s show) movie() bool {
	for _, f := range s.Filter {
		if f == "Movies" {
			return true
		}
	}
	return false
}

// job is one recording: scheduled, in progress, or finished.
type job struct {
	ID          string `json:"id"`
	Channel     string `json:"channel"`
	ChannelName string `json:"channelName,omitempty"`
	Start       int64  `json:"start"` // unix seconds, without padding
	End         int64  `json:"end"`
	show
	Rule     string       `json:"rule,omitempty"`
	Status   string       `json:"status"` // scheduled, recording, processing, done, failed, missed, cancelled, cleaned (by cleanup), deleted (by hand)
	Error    string       `json:"error,omitempty"`
	Began    int64        `json:"began,omitempty"` // when bytes started arriving
	Length   float64      `json:"length,omitempty"`
	Raw      string       `json:"raw,omitempty"`  // original broadcast, relative to the work folder
	File     string       `json:"file,omitempty"` // library file, relative to the recordings folder
	Size     int64        `json:"size,omitempty"`
	Ads      [][2]float64 `json:"ads,omitempty"`
	Position float64      `json:"position,omitempty"` // where playback stopped
	// Positions: where each profile stopped (profiles.go); Position is for no profile.
	Positions map[string]float64 `json:"positions,omitempty"`
	Conflict  bool               `json:"conflict,omitempty"`
	Watched   int64              `json:"watched,omitempty"`  // when playback first reached the end
	Captions  string             `json:"captions,omitempty"` // AI captions (captions.go): waiting, making, made or failed
	Intro     []float64          `json:"intro,omitempty"`    // [start, end] seconds in the library file (dvr_marks.go)
	Credits   []float64          `json:"credits,omitempty"`
	Cut       bool               `json:"cut,omitempty"` // ads were cut out: times differ from the broadcast
}

// clip says whether this is a clip someone cut (dvr_clip.go) rather than a recording.
func (j *job) clip() bool {
	return strings.HasPrefix(j.File, "Clips/") && strings.HasSuffix(j.File, ".mp4")
}

// rule records a series by its guide ID, or a channel at set times.
type rule struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // series, time or keyword (dvr_keyword.go)
	SeriesID string `json:"seriesId,omitempty"`
	Title    string `json:"title"`
	Channel  string `json:"channel,omitempty"` // empty: any channel (series)
	NewOnly  bool   `json:"newOnly,omitempty"`
	Start    int64  `json:"start,omitempty"`   // time rules: the first start
	Minutes  int    `json:"minutes,omitempty"` // time rules
	Repeat   string `json:"repeat,omitempty"`  // once, daily, weekdays, weekly
	Keep     int    `json:"keep,omitempty"`    // series: keep only the newest N recordings; 0 keeps all
	Before   *int   `json:"before,omitempty"`  // minutes to start early; nil uses the setting
	After    *int   `json:"after,omitempty"`   // minutes to end late; nil uses the setting
	// Keyword rules: Title holds the words; SportsOnly limits them to sports (follow a team).
	SportsOnly bool `json:"sportsOnly,omitempty"`
	// Priority: when tuners run out, higher wins (0 normal, 1 high, 2 highest).
	Priority int `json:"priority,omitempty"`
}

type dvrSettings struct {
	Format       string `json:"format"`       // av1 or original
	CutAds       bool   `json:"cutAds"`       // remove detected ads from the library copy (AV1 only)
	KeepOriginal bool   `json:"keepOriginal"` // keep the broadcast file after a verified conversion
	PadBefore    int    `json:"padBefore"`    // minutes
	PadAfter     int    `json:"padAfter"`
	LowSpaceGB   int    `json:"lowSpaceGB"`   // free space below this is "low": an alert, and cleanup if on
	CleanLow     bool   `json:"cleanLow"`     // delete the oldest recordings while space is low
	CleanWatched bool   `json:"cleanWatched"` // delete a recording 30 days after it was watched to the end
	TVFolder     string `json:"tvFolder"`     // inside the recordings folder; "" or "." is the folder itself
	MovieFolder  string `json:"movieFolder"`  // inside the recordings folder; "" means Movies
}

type dvrDB struct {
	Jobs     []*job      `json:"jobs"`
	Rules    []*rule     `json:"rules"`
	Settings dvrSettings `json:"settings"`
}

var defaultDVRSettings = dvrSettings{Format: "av1", PadBefore: 1, PadAfter: 2, LowSpaceGB: 50}

// dvrStore keeps the DVR's list in the recordings folder, next to the files it describes.
type dvrStore struct {
	path  string
	mu    sync.Mutex
	db    dvrDB
	saved []byte // what the file holds, so an unchanged list is not written again
	bad   string // why the file cannot be used ("is damaged"): never overwrite it then
}

func openDVRStore(path string) *dvrStore {
	s := &dvrStore{path: path, db: dvrDB{Settings: defaultDVRSettings}}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		log.Printf("DVR: cannot read %s (%v); recording is off until this is fixed", path, err)
		s.bad = "cannot be read"
	default:
		if err := json.Unmarshal(b, &s.db); err != nil {
			log.Printf("DVR: %s is damaged (%v). It is left untouched and recording is off; move it away to start fresh.", path, err)
			s.bad = "is damaged"
		}
	}
	if s.db.Settings.Format == "" {
		s.db.Settings = defaultDVRSettings
	}
	if s.db.Settings.LowSpaceGB == 0 { // lists saved before v1.7
		s.db.Settings.LowSpaceGB = defaultDVRSettings.LowSpaceGB
	}
	return s
}

// update changes the list under the lock and saves it.
func (s *dvrStore) update(fn func(*dvrDB)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.db)
	return s.saveLocked()
}

// read runs fn on the list under the lock, without saving.
func (s *dvrStore) read(fn func(*dvrDB)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.db)
}

func (s *dvrStore) saveLocked() error {
	if s.bad != "" {
		return fmt.Errorf("%s %s; not overwriting it", s.path, s.bad)
	}
	b, err := json.MarshalIndent(s.db, "", "  ")
	if err != nil {
		return err
	}
	if bytes.Equal(b, s.saved) {
		return nil // the scheduler passes every 15 s, mostly with nothing to change
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Clean(s.path)); err != nil {
		return err
	}
	s.saved = b
	return nil
}

// pads gives a job's start-early and end-late minutes: its rule's, else the setting.
func (d *dvrDB) pads(j *job) (before, after int) {
	before, after = d.Settings.PadBefore, d.Settings.PadAfter
	for _, r := range d.Rules {
		if r.ID == j.Rule && j.Rule != "" {
			if r.Before != nil {
				before = *r.Before
			}
			if r.After != nil {
				after = *r.After
			}
		}
	}
	return before, after
}

func (d *dvrDB) job(id string) *job {
	for _, j := range d.Jobs {
		if j.ID == id {
			return j
		}
	}
	return nil
}
