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
	readyKey         string // what it plays, for keeping it ready (ready.go); "" for recordings
	started          time.Time
	cancel           context.CancelFunc
	done             chan struct{} // closed once ffmpeg exited and the folder is gone
	lastHit          atomic.Int64  // unix nanos of the last playlist or segment request

	mu     sync.Mutex
	tracks []audioTrack // the broadcast's audio tracks, once ffmpeg has read them
	source []string     // ffmpeg's lines about the input streams (stats.go)
	opts   encodeOpts

	file   bool        // plays a recording, so it holds no tuner
	device string      // the kind of device watching, from its browser (usage.go); guarded by manager.mu
	keep   int         // seconds of chunks kept for rewinding
	ended  atomic.Bool // ffmpeg finished (end of a recording)
	endAt  time.Time   // when it did; set before ended
	ts     timeshift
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
	hub     *hub // shared tuner connections
	idle    time.Duration
	command func(ctx context.Context, src string, o encodeOpts, dir string) *exec.Cmd

	mu       sync.Mutex
	sessions map[string]*session
	ready    map[string]string   // readyKey -> a stream kept ready after its viewer left (ready.go)
	opening  map[string]*opening // viewer -> what that viewer is starting (stream_ctl.go)
}

func newManager(root string, dev *device, idle time.Duration) *manager {
	m := &manager{root: root, dev: dev, hub: newHub(dev), idle: idle, command: ffmpegCommand, sessions: map[string]*session{}, ready: map[string]string{}, opening: map[string]*opening{}}
	m.hub.yield = m.dropReady // a channel kept ready gives its tuner to anything that needs one
	return m
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// start starts a stream. opened only limits the opening: the stream outlives the request that asked for it.
func (m *manager) start(opened context.Context, channel string, o encodeOpts) (*session, error) {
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
	var in *tap
	if src == "" { // live: join (or open) the channel's shared tuner connection
		octx, ocancel := context.WithTimeout(opened, 15*time.Second)
		t, err := m.hub.open(octx, channel, "viewer")
		ocancel()
		if err != nil {
			cancel()
			os.RemoveAll(dir)
			return nil, err
		}
		in, src = t, "pipe:0"
		context.AfterFunc(ctx, func() { t.Close() }) // stopping the stream leaves the feed
	}
	cmd := m.command(ctx, src, o, dir)
	if in != nil {
		cmd.Stdin = in
	}
	logR, logW := io.Pipe()
	cmd.Stdout, cmd.Stderr = logW, logW
	cmd.WaitDelay = 3 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		if in != nil {
			in.Close()
		}
		os.RemoveAll(dir)
		return nil, fmt.Errorf("cannot start ffmpeg: %w", err)
	}
	s := &session{id: id, dir: dir, channel: channel, started: time.Now(), cancel: cancel, done: make(chan struct{}),
		file: o.File != "", keep: o.Keep, readyKey: readyKey(channel, o), opts: o}
	go scanFFmpeg(logR, "stream "+id[:8]+":", func(t []audioTrack, src []string) {
		s.mu.Lock()
		s.tracks, s.source = t, src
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
		s.endAt = time.Now()
		s.ended.Store(true)
		if s.file {
			m.lingerAfterEnd(ctx, s) // the viewer still has the last minutes to watch
		}
		cancel()
		if in != nil {
			in.Close() // waits until the tuner is free when this was its last reader
		}
		m.forgetReady(s)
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
// a tune-only antenna stream, a moment to show the tuner accepted the channel. It ends
// again when ctx does: the viewer left or picked something else.
func (m *manager) play(ctx context.Context, channel string, o encodeOpts) (*session, error) {
	if s := m.unpark(readyKey(channel, o)); s != nil {
		log.Printf("stream %s: channel %s was kept ready", s.id[:8], channel)
		return s, nil
	}
	s, err := m.start(ctx, channel, o)
	if err != nil {
		return nil, err
	}
	if o.Quality != "antenna" {
		return s, m.waitReady(ctx, s, readyTimeout)
	}
	select {
	case <-s.done:
		return nil, errors.New("the tuner did not take this channel; both tuners may be busy")
	case <-ctx.Done():
		m.stop(s.id)
		return nil, ctx.Err()
	case <-time.After(1500 * time.Millisecond):
		return s, nil
	}
}

// waitReady blocks until ffmpeg wrote its first playlist, or fails.
func (m *manager) waitReady(ctx context.Context, s *session, timeout time.Duration) error {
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
			if s.file {
				return errors.New("this recording could not be played; the SignalHop log has the reason")
			}
			return errors.New("the tuner did not send this channel; both tuners may be busy or the signal is too weak")
		case <-ctx.Done():
			m.stop(s.id)
			return ctx.Err()
		case <-deadline:
			m.stop(s.id)
			return errors.New("timed out waiting for the first video segment")
		case <-tick.C:
		}
	}
}
