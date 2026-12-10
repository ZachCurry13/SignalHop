package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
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
	Status   string       `json:"status"` // scheduled, recording, processing, done, failed, missed, cancelled
	Error    string       `json:"error,omitempty"`
	Began    int64        `json:"began,omitempty"` // when bytes started arriving
	Length   float64      `json:"length,omitempty"`
	Raw      string       `json:"raw,omitempty"`  // original broadcast, relative to the work folder
	File     string       `json:"file,omitempty"` // library file, relative to the recordings folder
	Size     int64        `json:"size,omitempty"`
	Ads      [][2]float64 `json:"ads,omitempty"`
	Position float64      `json:"position,omitempty"` // where playback stopped
	Conflict bool         `json:"conflict,omitempty"`
}

// rule records a series by its guide ID, or a channel at set times.
type rule struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // series or time
	SeriesID string `json:"seriesId,omitempty"`
	Title    string `json:"title"`
	Channel  string `json:"channel,omitempty"` // empty: any channel (series)
	NewOnly  bool   `json:"newOnly,omitempty"`
	Start    int64  `json:"start,omitempty"`   // time rules: the first start
	Minutes  int    `json:"minutes,omitempty"` // time rules
	Repeat   string `json:"repeat,omitempty"`  // once, daily, weekdays, weekly
}

type dvrSettings struct {
	Format       string `json:"format"`       // av1 or original
	CutAds       bool   `json:"cutAds"`       // remove detected ads from the library copy (AV1 only)
	KeepOriginal bool   `json:"keepOriginal"` // keep the broadcast file after a verified conversion
	PadBefore    int    `json:"padBefore"`    // minutes
	PadAfter     int    `json:"padAfter"`
}

type dvrDB struct {
	Jobs     []*job      `json:"jobs"`
	Rules    []*rule     `json:"rules"`
	Settings dvrSettings `json:"settings"`
}

var defaultDVRSettings = dvrSettings{Format: "av1", PadBefore: 1, PadAfter: 2}

// dvrStore keeps the DVR's list in the recordings folder, next to the files it describes.
type dvrStore struct {
	path string
	mu   sync.Mutex
	db   dvrDB
	bad  bool // the file exists but does not parse: never overwrite it
}

func openDVRStore(path string) *dvrStore {
	s := &dvrStore{path: path, db: dvrDB{Settings: defaultDVRSettings}}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		log.Printf("DVR: cannot read %s (%v); recordings are not saved until this is fixed", path, err)
		s.bad = true
	default:
		if err := json.Unmarshal(b, &s.db); err != nil {
			log.Printf("DVR: %s is damaged (%v). It is left untouched and recording is off; move it away to start fresh.", path, err)
			s.bad = true
		}
	}
	if s.db.Settings.Format == "" {
		s.db.Settings = defaultDVRSettings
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
	if s.bad {
		return fmt.Errorf("%s is damaged; not overwriting it", s.path)
	}
	b, err := json.MarshalIndent(s.db, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Clean(s.path))
}

func (d *dvrDB) job(id string) *job {
	for _, j := range d.Jobs {
		if j.ID == id {
			return j
		}
	}
	return nil
}
