package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

type session struct {
	id, dir, channel string
	started          time.Time
	cancel           context.CancelFunc
	done             chan struct{} // closed once ffmpeg exited and the folder is gone
	lastHit          atomic.Int64  // unix nanos of the last playlist or segment request

	mu     sync.Mutex
	tracks []audioTrack // the broadcast's audio tracks, once ffmpeg has read them

	file  bool        // plays a recording, so it holds no tuner
	keep  int         // seconds of chunks kept for rewinding
	ended atomic.Bool // ffmpeg finished (end of a recording)
	ts    timeshift
}

func (s *session) audioTracks() []audioTrack {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tracks
}

// touch marks the session as watched now, without shortening a paused viewer's hold.
func (s *session) touch() {
	now := time.Now().UnixNano()
	if s.lastHit.Load() < now {
		s.lastHit.Store(now)
	}
}

type manager struct {
	root    string
	disk    string // rewind buffers go here when the recordings folder is usable; "" = RAM only
	dev     *device
	idle    time.Duration
	command func(ctx context.Context, src string, o encodeOpts, dir string) *exec.Cmd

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

func (m *manager) start(channel string, o encodeOpts) (*session, error) {
	id := newID()
	root := m.root
	if o.Keep > ramKeep && m.disk != "" {
		root = m.disk
	}
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("cannot write stream files: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	src := o.File
	if src == "" {
		src = m.dev.streamURL(channel)
	}
	if src == "" {
		cancel()
		os.RemoveAll(dir)
		return nil, errors.New("no tuner found yet")
	}
	cmd := m.command(ctx, src, o, dir)
	logR, logW := io.Pipe()
	cmd.Stdout, cmd.Stderr = logW, logW
	cmd.WaitDelay = 3 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		os.RemoveAll(dir)
		return nil, fmt.Errorf("cannot start ffmpeg: %w", err)
	}
	s := &session{id: id, dir: dir, channel: channel, started: time.Now(), cancel: cancel, done: make(chan struct{}),
		file: o.File != "", keep: o.Keep}
	go scanFFmpeg(logR, "stream "+id[:8]+":", func(t []audioTrack) {
		s.mu.Lock()
		s.tracks = t
		s.mu.Unlock()
	})
	s.touch()
	m.mu.Lock()
	m.sessions[id] = s
	m.mu.Unlock()
	log.Printf("stream %s: channel %s, %s quality, audio %d, hardware %v", id[:8], channel, o.Quality, o.Audio, o.HW)

	go func() {
		cmd.Wait()
		logW.Close()
		s.ended.Store(true)
		if s.file {
			m.lingerAfterEnd(ctx, s) // the viewer still has the last minutes to watch
		}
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

// play starts a stream and waits until it is usable: the first video chunk, or for
// a tune-only antenna stream, a moment to show the tuner accepted the channel.
func (m *manager) play(channel string, o encodeOpts) (*session, error) {
	s, err := m.start(channel, o)
	if err != nil {
		return nil, err
	}
	if o.Quality != "antenna" {
		return s, m.waitReady(s, readyTimeout)
	}
	select {
	case <-s.done:
		return nil, errors.New("the tuner did not take this channel; both tuners may be busy")
	case <-time.After(1500 * time.Millisecond):
		return s, nil
	}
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

// pausedHold is how long one keep-alive from a paused viewer holds the stream.
// Background tabs may only run timers once a minute, so 15 s is too short.
const pausedHold = 3 * time.Minute

// hold keeps a paused viewer's stream (and its tuner) for pausedHold.
func (m *manager) hold(id string) {
	m.mu.Lock()
	s := m.sessions[id]
	m.mu.Unlock()
	if s != nil {
		s.lastHit.Store(time.Now().Add(pausedHold).UnixNano())
	}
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

func (m *manager) get(id string) *session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}
