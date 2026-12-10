package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// recording is one show being saved, straight from the tuner, as broadcast.
type recording struct {
	channel, path string
	began         atomic.Int64 // unix seconds of the first bytes
	cancel        context.CancelFunc
	done          chan struct{}
}

var errTunersBusy = errors.New("both tuners are busy")

// streamClient waits at most 10 s for the tuner to answer; the stream itself runs for hours.
var streamClient = &http.Client{Transport: &http.Transport{
	DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
	ResponseHeaderTimeout: 10 * time.Second,
}}

// startRecording begins saving a job now; it ends at the job's padded end.
func (d *dvr) startRecording(j job, padAfter int) {
	raw := filepath.Join("raw", j.ID+".ts")
	ctx, cancel := context.WithDeadline(context.Background(), time.Unix(j.End+int64(padAfter)*60, 0))
	r := &recording{channel: j.Channel, path: filepath.Join(d.work, raw), cancel: cancel, done: make(chan struct{})}
	d.mu.Lock()
	d.active[j.ID] = r
	d.mu.Unlock()
	saveIgnoringDamage(d.store.update(func(db *dvrDB) {
		if x := db.job(j.ID); x != nil {
			x.Status, x.Raw = "recording", raw
		}
	}))
	log.Printf("recording %s: %s on %s", j.ID, j.Title, j.Channel)
	go d.run(ctx, j.ID, r)
}

// run saves the stream, reconnecting after drops, until the deadline or a stop.
func (d *dvr) run(ctx context.Context, id string, r *recording) {
	defer func() {
		if p := recover(); p != nil { // one bad recording must not stop live TV for everyone
			log.Printf("recording %s: crashed: %v", id, p)
			d.finish(id, r.began.Load(), fmt.Errorf("recording stopped by an internal error: %v", p))
		}
		r.cancel()
		d.mu.Lock()
		delete(d.active, id)
		d.mu.Unlock()
		close(r.done)
	}()
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		d.finish(id, 0, fmt.Errorf("cannot write the recording: %w", err))
		return
	}
	defer f.Close()
	var lastErr error
	for ctx.Err() == nil {
		err := d.pull(ctx, r, f)
		if errors.Is(err, errTunersBusy) && d.freeTuner() {
			// a live viewer was stopped; give the tuner a moment to free up so a
			// second viewer isn't stopped too
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
			continue
		}
		if ctx.Err() != nil {
			break
		}
		lastErr = err
		log.Printf("recording %s: %v; trying again in 3 s", id, err)
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
	if r.began.Load() == 0 {
		d.finish(id, 0, fmt.Errorf("no video was received (%v)", lastErr))
		return
	}
	d.finish(id, r.began.Load(), nil)
}

// pull copies the tuner's stream into f until it ends, stalls for 15 s, or ctx ends.
func (d *dvr) pull(ctx context.Context, r *recording, f *os.File) error {
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	u := d.dev.streamURL(r.channel)
	if u == "" {
		return errors.New("no tuner found yet")
	}
	req, _ := http.NewRequestWithContext(pctx, http.MethodGet, u, nil)
	resp, err := streamClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusServiceUnavailable {
		return errTunersBusy
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tuner answered %s", resp.Status)
	}
	stall := time.AfterFunc(15*time.Second, cancel)
	defer stall.Stop()
	buf := make([]byte, 256<<10)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			stall.Reset(15 * time.Second)
			if r.began.Load() == 0 {
				r.began.Store(time.Now().Unix())
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				r.cancel() // a full disk won't fix itself by retrying
				return fmt.Errorf("writing failed: %w", werr)
			}
		}
		if err == io.EOF {
			return errors.New("the tuner ended the stream")
		}
		if err != nil {
			return err
		}
	}
}

// freeTuner stops the longest-running live viewer so a recording can start.
func (d *dvr) freeTuner() bool {
	s := d.m.oldestOnTuner()
	if s == nil {
		return false
	}
	log.Printf("recording needs a tuner: stopping live stream %s", s.id[:8])
	d.m.stop(s.id)
	return true
}

// finish marks a recording as saved (and queues it for export) or failed.
func (d *dvr) finish(id string, began int64, err error) {
	saveIgnoringDamage(d.store.update(func(db *dvrDB) {
		j := db.job(id)
		if j == nil {
			return
		}
		if began > 0 {
			j.Began = began
		}
		if err != nil {
			j.Status, j.Error = "failed", err.Error()
			return
		}
		j.Status = "processing"
	}))
	if err == nil {
		d.queue <- id
	}
	log.Printf("recording %s: finished (%v)", id, err)
}

// stopRecording ends a recording early; what was saved is kept.
func (d *dvr) stopRecording(id string) {
	d.mu.Lock()
	r := d.active[id]
	d.mu.Unlock()
	if r != nil {
		r.cancel()
		<-r.done
	}
}

// oldestOnTuner is the longest-running stream that holds a tuner (not one playing a file).
func (m *manager) oldestOnTuner() *session {
	m.mu.Lock()
	defer m.mu.Unlock()
	var old *session
	for _, s := range m.sessions {
		if !s.file && (old == nil || s.started.Before(old.started)) {
			old = s
		}
	}
	return old
}
