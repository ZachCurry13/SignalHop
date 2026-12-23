package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"sync"
)

// settings are choices made in the web page, plus sign-ins that should survive a restart.
type settings struct {
	TunerHost string `json:"tunerHost,omitempty"`
	DeviceID  string `json:"deviceId,omitempty"`
	HWEncode  bool   `json:"hwEncode,omitempty"`
	// SHA-256 of each sign-in token -> expiry (unix seconds); the tokens themselves are never stored.
	Logins map[string]int64 `json:"logins,omitempty"`
	// Library refresh and alerts (outside.go). Keys stay here, in the config folder, and are never sent to the page.
	Library libraryConf `json:"library,omitempty"`
	Alerts  alertConf   `json:"alerts,omitempty"`
	// IPTVKey is the secret in the links for other apps (iptv.go); empty means off.
	IPTVKey string `json:"iptvKey,omitempty"`
	// AI on the home network (ai.go): addresses and switches, off by default.
	AI aiConf `json:"ai,omitempty"`
	// RecordingsDir is a folder picked in the page when /recordings was missing (dvr_folder.go).
	RecordingsDir string `json:"recordingsDir,omitempty"`
	// Display: TV text size and caption look (display.go).
	Display displayConf `json:"display,omitempty"`
	// Reminders: shows to announce on open pages and TVs (reminders.go).
	Reminders []reminder `json:"reminders,omitempty"`
	// Lock: PIN-locked channels (lock.go).
	Lock lockConf `json:"lock,omitempty"`
	// Profiles: favorites and hidden channels per person (profiles.go).
	Profiles map[string]profile `json:"profiles,omitempty"`
}

// store keeps settings in memory and, when the folder is mounted and writable, in <dir>/settings.json.
type store struct {
	path   string
	usable bool
	why    string // what keeps settings from being saved, when not usable

	mu  sync.Mutex
	cfg settings
}

func openStore(dir string) *store {
	s := &store{path: filepath.Join(dir, "settings.json"), why: "no writable " + dir + " folder"}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		log.Printf("No %s folder mounted: the tuner is found again at every start, and choices made in the page last until restart.", dir)
		return s
	}
	data, err := os.ReadFile(s.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		log.Printf("WARNING: cannot read %s (%v); settings will not be saved.", s.path, err)
		s.why = s.path + " cannot be read"
		return s
	case json.Unmarshal(data, &s.cfg) != nil:
		log.Printf("WARNING: %s is damaged and will not be overwritten. Fix or delete it to save settings again.", s.path)
		s.cfg = settings{}
		s.why = s.path + " is damaged; fix or delete it, then restart"
		return s
	}
	if err := writable(dir); err != nil {
		log.Printf("WARNING: %s is not writable by uid %d gid %d (%v); settings will not be saved.", dir, os.Getuid(), os.Getgid(), err)
		return s
	}
	s.usable = true
	return s
}

// saves says whether changes outlive a restart (a writable /config).
func (s *store) saves() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.usable
}

func (s *store) get() settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cfg // update changes these two maps in place; everything else is replaced whole
	c.Logins, c.Profiles = maps.Clone(c.Logins), maps.Clone(c.Profiles)
	return c
}

// update changes the settings in memory and saves them if it can.
func (s *store) update(change func(*settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(&s.cfg)
	if !s.usable {
		return errors.New("not saved: " + s.why)
	}
	data, _ := json.MarshalIndent(s.cfg, "", "  ")
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path) // whole-file swap so a crash never leaves half a file
}
