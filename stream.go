package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// presets are the ffmpeg encode settings per quality choice.
var presets = map[string][]string{
	"high": {"-c:v", "libx264", "-preset", "veryfast", "-crf", "21", "-vf", "yadif",
		"-c:a", "aac", "-b:a", "192k", "-ac", "2"},
	"mobile": {"-c:v", "libx264", "-preset", "veryfast", "-b:v", "2800k", "-maxrate", "3000k", "-bufsize", "6000k",
		"-vf", "yadif,scale=-2:720", "-c:a", "aac", "-b:a", "128k", "-ac", "2"},
}

func ffmpegCommand(ctx context.Context, src, quality, dir string) *exec.Cmd {
	args := []string{"-hide_banner", "-loglevel", "error",
		"-rw_timeout", "10000000", // give up after 10 s without data from the tuner
		"-i", src, "-map", "0:v:0", "-map", "0:a:0?"}
	args = append(args, presets[quality]...)
	args = append(args, "-f", "hls", "-hls_time", "2", "-hls_list_size", "5", "-hls_flags", "delete_segments",
		"-hls_segment_filename", filepath.Join(dir, "seg%05d.ts"), filepath.Join(dir, "index.m3u8"))
	return exec.CommandContext(ctx, "ffmpeg", args...)
}

type session struct {
	id, dir string
	cancel  context.CancelFunc
	done    chan struct{} // closed once ffmpeg exited and the folder is gone
	lastHit atomic.Int64  // unix nanos of the last playlist or segment request
}

func (s *session) touch() { s.lastHit.Store(time.Now().UnixNano()) }

type manager struct {
	root    string
	dev     *device
	idle    time.Duration
	command func(ctx context.Context, src, quality, dir string) *exec.Cmd

	mu       sync.Mutex
	sessions map[string]*session
}

func newManager(root string, dev *device, idle time.Duration) *manager {
	return &manager{root: root, dev: dev, idle: idle, command: ffmpegCommand, sessions: map[string]*session{}}
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (m *manager) start(channel, quality string) (*session, error) {
	id := newID()
	dir := filepath.Join(m.root, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("cannot write stream files: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := m.command(ctx, m.dev.streamURL(channel), quality, dir)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr // ffmpeg errors land in the container log
	cmd.WaitDelay = 3 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		os.RemoveAll(dir)
		return nil, fmt.Errorf("cannot start ffmpeg: %w", err)
	}
	s := &session{id: id, dir: dir, cancel: cancel, done: make(chan struct{})}
	s.touch()
	m.mu.Lock()
	m.sessions[id] = s
	m.mu.Unlock()
	log.Printf("stream %s: channel %s, %s quality", id[:8], channel, quality)

	go func() {
		cmd.Wait()
		cancel()
		m.mu.Lock()
		delete(m.sessions, id)
		m.mu.Unlock()
		os.RemoveAll(dir)
		close(s.done)
		log.Printf("stream %s: stopped", id[:8])
	}()
	return s, nil
}

// waitReady blocks until ffmpeg wrote its first playlist, or fails.
func (m *manager) waitReady(s *session, timeout time.Duration) error {
	deadline := time.After(timeout)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		s.touch() // keeps the idle reaper off while ffmpeg warms up
		if _, err := os.Stat(filepath.Join(s.dir, "index.m3u8")); err == nil {
			return nil
		}
		select {
		case <-s.done:
			return errors.New("the tuner did not send this channel; both tuners may be busy or the signal is too weak")
		case <-deadline:
			m.stop(s.id)
			return errors.New("timed out waiting for the first video segment")
		case <-tick.C:
		}
	}
}

// touch marks a session as watched; false if it no longer exists.
func (m *manager) touch(id string) bool {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s != nil {
		s.touch()
	}
	return s != nil
}

// stop kills a session and waits briefly so its tuner is free before the next start.
func (m *manager) stop(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s == nil {
		return
	}
	s.cancel()
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
	}
}

func (m *manager) stopAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.stop(id)
	}
}

// reapIdle stops sessions nobody has fetched from within m.idle.
func (m *manager) reapIdle() {
	cutoff := time.Now().Add(-m.idle).UnixNano()
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.sessions {
		if s.lastHit.Load() < cutoff {
			log.Printf("stream %s: idle, stopping", id[:8])
			s.cancel()
		}
	}
}

func (m *manager) reapLoop(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.reapIdle()
		}
	}
}
