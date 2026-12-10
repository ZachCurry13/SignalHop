package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

// settings are the choices made in the web page.
type settings struct {
	TunerHost string `json:"tunerHost,omitempty"`
	DeviceID  string `json:"deviceId,omitempty"`
}

// store keeps settings in <dir>/settings.json when that folder is mounted and writable.
type store struct {
	path   string
	usable bool
}

func openStore(dir string) (*store, settings) {
	s := &store{path: filepath.Join(dir, "settings.json")}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		log.Printf("No %s folder mounted: the tuner is found again at every start, and choices made in the page last until restart.", dir)
		return s, settings{}
	}
	var cfg settings
	data, err := os.ReadFile(s.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		log.Printf("WARNING: cannot read %s (%v); settings will not be saved.", s.path, err)
		return s, settings{}
	case json.Unmarshal(data, &cfg) != nil:
		log.Printf("WARNING: %s is damaged and will not be overwritten. Fix or delete it to save settings again.", s.path)
		return s, settings{}
	}
	if err := writable(dir); err != nil {
		log.Printf("WARNING: %s is not writable by uid %d gid %d (%v); settings will not be saved.", dir, os.Getuid(), os.Getgid(), err)
		return s, cfg
	}
	s.usable = true
	return s, cfg
}

func (s *store) save(cfg settings) error {
	if !s.usable {
		return errors.New("not saved: no writable /config folder")
	}
	data, _ := json.MarshalIndent(cfg, "", "  ")
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path) // whole-file swap so a crash never leaves half a file
}
