package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"syscall"
	"time"
)

// dvr records shows to the recordings folder. Its working files (original
// broadcasts, rewind buffers, its list) live in a hidden .signalhop folder there;
// finished recordings are named for media servers (see dvr_names.go).
type dvr struct {
	dir   string // recordings folder; finished files go here
	work  string // dir/.signalhop
	store *dvrStore
	dev   *device
	m     *manager
	g     *guide
	queue chan string // jobs waiting for ads detection and export

	tickMu sync.Mutex // one schedule pass at a time, so a show never starts twice
	mu     sync.Mutex
	active map[string]*recording // job ID -> running recording
	soon   *soonNotice
	av1HW  bool        // the GPU can encode AV1
	out    *outside    // library refresh and alerts; nil in tests
	ai     *ai         // AI captions (captions.go); nil when off or in tests
	capQ   chan string // recordings waiting for AI captions
	lowAt  int64       // when the last low-space alert went out
}

// soonNotice warns the viewer whose stream a recording is about to take over.
type soonNotice struct {
	Title   string `json:"title"`
	At      int64  `json:"at"`
	Channel string `json:"channel"` // live viewing of this channel will be stopped
}

var jobIDRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

func newJobID() string { return newID()[:16] }

// openDVR turns recording on when dir is writable; otherwise it returns nil and
// the page shows no recording features.
func openDVR(dir string, dev *device, m *manager, g *guide) *dvr {
	work := filepath.Join(dir, ".signalhop")
	if err := writable(filepath.Join(work, "raw")); err != nil {
		dvrOff = fmt.Sprintf("Recording is off: SignalHop (user %d) cannot save in %s. Mount a folder it can write to there, then restart.", os.Getuid(), dir)
		log.Printf("Recording is off: %s is not writable by uid %d gid %d (%v). Mount a folder there to record and to rewind live TV beyond 10 minutes.",
			dir, os.Getuid(), os.Getgid(), err)
		return nil
	}
	for _, sub := range []string{"live", "tmp"} {
		os.MkdirAll(filepath.Join(work, sub), 0o700)
	}
	os.RemoveAll(filepath.Join(work, "live")) // rewind buffers of a previous run
	os.MkdirAll(filepath.Join(work, "live"), 0o700)
	// Media servers skip this folder: Plex reads .plexignore, Jellyfin and Emby read .ignore.
	for _, name := range []string{".plexignore", ".ignore"} {
		os.WriteFile(filepath.Join(work, name), []byte("*\n"), 0o644)
	}
	d := &dvr{dir: dir, work: work, store: openDVRStore(filepath.Join(work, "dvr.json")),
		dev: dev, m: m, g: g, queue: make(chan string, 256), active: map[string]*recording{}}
	if d.store.bad {
		return nil
	}
	m.disk = filepath.Join(work, "live")
	d.recover()
	log.Printf("Recording is on: %s", dir)
	return d
}

// recover finishes what a restart interrupted: a show still on the air carries on
// recording into the same file; one that has ended is kept and processed.
func (d *dvr) recover() {
	var again []string
	d.store.update(func(db *dvrDB) {
		now := time.Now().Unix()
		for _, j := range db.Jobs {
			switch {
			case j.Status == "recording" && now < j.End+int64(after(db, j))*60:
				j.Status, j.Error = "scheduled", "SignalHop restarted during this recording, so a few seconds may be missing."
			case j.Status == "recording":
				j.Status, j.Error = "processing", "SignalHop restarted during this recording, so it may be incomplete."
				again = append(again, j.ID)
			case j.Status == "processing":
				again = append(again, j.ID)
			}
		}
	})
	for _, id := range again {
		d.queue <- id
	}
}

func after(db *dvrDB, j *job) int { _, a := db.pads(j); return a }

// freeSpace reports the bytes free in the recordings folder.
func (d *dvr) freeSpace() int64 {
	var st syscall.Statfs_t
	if syscall.Statfs(d.dir, &st) != nil {
		return -1
	}
	return int64(st.Bavail) * int64(st.Bsize)
}

// source finds the file to play for a recording, and whether it is still growing.
func (d *dvr) source(id string) (path string, growing bool, err error) {
	d.store.read(func(db *dvrDB) {
		j := db.job(id)
		switch {
		case j == nil:
			err = errors.New("no such recording")
		case j.File != "":
			path = filepath.Join(d.dir, j.File)
		case j.Raw != "":
			path, growing = filepath.Join(d.work, j.Raw), j.Status == "recording"
		default:
			err = errors.New("this recording has no video yet")
		}
	})
	if err == nil {
		if _, e := os.Stat(path); e != nil {
			err = errors.New("the recording's file is missing")
		}
	}
	return path, growing, err
}

// recordingOf returns the growing file of a channel being recorded now, so a
// viewer can watch it without using a second tuner.
func (d *dvr) recordingOf(channel string) (path string, began int64, ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, r := range d.active {
		if r.channel == channel && r.began.Load() > 0 {
			return r.path, r.began.Load(), true
		}
	}
	return "", 0, false
}

func (d *dvr) notice() *soonNotice {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.soon
}

// saveIgnoringDamage logs a failed save; the in-memory list keeps working.
func saveIgnoringDamage(err error) {
	if err != nil {
		log.Printf("DVR: could not save the recordings list: %v", err)
	}
}

// detectAV1 runs a short test encode to see whether the GPU can make AV1.
func (d *dvr) detectAV1() {
	if _, err := os.Stat(vaapiDevice); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-vaapi_device", vaapiDevice,
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30", "-t", "1", "-vf", "format=nv12,hwupload",
		"-c:v", "av1_vaapi", "-f", "null", "-").Run()
	d.mu.Lock()
	d.av1HW = err == nil
	d.mu.Unlock()
	log.Printf("AV1 on the GPU: %v", err == nil)
}

// channelsRecording lists the channels being recorded now, one entry per tuner.
func (d *dvr) channelsRecording() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, r := range d.active {
		out = append(out, r.channel)
	}
	return out
}
