package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pause and rewind. ffmpeg keeps writing one-second chunks and its own short
// playlist; old chunks stay on disk for up to `keep` seconds. Each viewer asks
// for live.m3u8?delay=N and gets a normal short live playlist that ends N
// seconds before the newest chunk, so any player can rewind without loading a
// playlist of thousands of lines.

const (
	diskKeep = 3*3600 + 30*60 // 3½ hours: a full football game with overtime
	ramKeep  = 10 * 60        // without a recordings folder the buffer lives in RAM
)

type timeshift struct {
	mu     sync.Mutex
	durs   map[int]float64 // chunk number -> length in seconds, as ffmpeg reported it
	latest int
	pruned int // chunks below this number are deleted
}

var segNameRe = regexp.MustCompile(`^seg(\d+)\.ts$`)

// scan reads ffmpeg's playlist and remembers the newest chunks' lengths. Call with ts.mu held.
func (s *session) scan() error {
	b, err := os.ReadFile(filepath.Join(s.dir, "index.m3u8"))
	if err != nil {
		return err
	}
	if s.ts.durs == nil {
		s.ts.durs = map[int]float64{}
		s.ts.latest = -1
	}
	d := 1.0
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "#EXTINF:"); ok {
			d, _ = strconv.ParseFloat(strings.TrimSuffix(v, ","), 64)
		} else if m := segNameRe.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[1])
			s.ts.durs[n] = d
			s.ts.latest = max(s.ts.latest, n)
		}
	}
	if s.ts.latest < 0 {
		return errors.New("no video yet")
	}
	return nil
}

func (s *session) dur(n int) float64 {
	if d := s.ts.durs[n]; d > 0 {
		return d
	}
	return 1 // chunks are one second long
}

// livePlaylist is ffmpeg's live playlist moved `delay` seconds into the past. When a recording
// has been prepared to its end nothing new comes, but a viewer behind still has to get there:
// the playlist moves on, a second each second.
func (s *session) livePlaylist(delay int) ([]byte, error) {
	s.ts.mu.Lock()
	defer s.ts.mu.Unlock()
	if err := s.scan(); err != nil {
		return nil, err
	}
	if s.ended.Load() {
		delay -= int(time.Since(s.endAt).Seconds())
	}
	oldest := max(s.ts.pruned, s.ts.latest-max(s.keep, 6)+1, 0)
	end, back := s.ts.latest, 0.0
	for end > oldest && back < float64(delay) {
		back += s.dur(end)
		end--
	}
	first := max(oldest, end-5)
	target := 1.0
	for n := first; n <= end; n++ {
		target = max(target, s.dur(n))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:%d\n", int(math.Ceil(target)), first)
	for n := first; n <= end; n++ {
		fmt.Fprintf(&b, "#EXTINF:%.3f,\nseg%05d.ts\n", s.dur(n), n)
	}
	if s.ended.Load() && end == s.ts.latest {
		b.WriteString("#EXT-X-ENDLIST\n")
	}
	return []byte(b.String()), nil
}

// age is how many seconds of video there are to go back to: a stream that was kept ready has some already.
func (s *session) age() int {
	s.ts.mu.Lock()
	defer s.ts.mu.Unlock()
	if s.scan() != nil {
		return 0
	}
	return s.ts.latest + 1 - s.ts.pruned
}

// prune deletes chunks older than the rewind window.
func (s *session) prune() {
	if s.keep == 0 {
		return // ffmpeg deletes its own chunks
	}
	s.ts.mu.Lock()
	defer s.ts.mu.Unlock()
	if s.scan() != nil {
		return
	}
	for ; s.ts.pruned <= s.ts.latest-s.keep; s.ts.pruned++ {
		os.Remove(filepath.Join(s.dir, fmt.Sprintf("seg%05d.ts", s.ts.pruned)))
		delete(s.ts.durs, s.ts.pruned)
	}
}
