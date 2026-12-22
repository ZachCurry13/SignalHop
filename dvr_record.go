package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// recording is one show being saved, straight from the tuner, as broadcast.
type recording struct {
	id, channel, path string
	began             atomic.Int64 // unix seconds of the first bytes
	cancel            context.CancelFunc
	done              chan struct{}
}

// startRecording begins saving a job now; it ends at the job's padded end.
func (d *dvr) startRecording(j job, padAfter int) {
	raw := filepath.Join("raw", j.ID+".ts")
	ctx, cancel := context.WithDeadline(context.Background(), time.Unix(j.End+int64(padAfter)*60, 0))
	r := &recording{id: j.ID, channel: j.Channel, path: filepath.Join(d.work, raw), cancel: cancel, done: make(chan struct{})}
	// Carrying on after a restart: the file already starts at the first bytes saved
	// then, so viewers joining "live" are placed from that time, not from now.
	r.began.Store(j.Began)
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
		d.finish(id, r.began.Load(), fmt.Errorf("cannot write the recording: %w", err))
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
		if errors.Is(err, errWriting) { // a full disk won't fix itself by retrying
			log.Printf("recording %s: %v", id, err)
			saveIgnoringDamage(d.store.update(func(db *dvrDB) {
				if j := db.job(id); j != nil {
					j.Error = "The recording stopped early: " + err.Error() + "."
				}
			}))
			d.alertJob(id, alertFailed, "recording stopped early")
			break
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

var errWriting = errors.New("its file could not be written")

// pull copies the channel's shared tuner stream into f until it ends or ctx ends.
func (d *dvr) pull(ctx context.Context, r *recording, f *os.File) error {
	octx, cancel := context.WithTimeout(ctx, 15*time.Second)
	t, err := d.m.hub.open(octx, r.channel, "recording")
	cancel()
	if err != nil {
		return err
	}
	defer t.Close()
	stop := context.AfterFunc(ctx, func() { t.Close() })
	defer stop()
	buf := make([]byte, 256<<10)
	for {
		n, err := t.Read(buf)
		if n > 0 {
			if r.began.Load() == 0 {
				now := time.Now().Unix()
				r.began.Store(now)
				saveIgnoringDamage(d.store.update(func(db *dvrDB) { // kept, so a restart carries it on
					if x := db.job(r.id); x != nil && x.Began == 0 {
						x.Began = now
					}
				}))
			}
			if _, err := f.Write(buf[:n]); err != nil {
				return fmt.Errorf("%w: %w", errWriting, err)
			}
		}
		if err != nil {
			return errors.New("the tuner stream ended")
		}
	}
}

// freeTuner ends the oldest live viewing (everyone on that tuner) so a recording can start.
func (d *dvr) freeTuner() bool {
	ch, ok := d.m.hub.takeOver()
	if ok {
		log.Printf("recording needs a tuner: stopped live viewing of %s", ch)
	}
	return ok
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
			j.Status, j.Error = "failed", err.Error()+"."
			if began == 0 { // no video at all: nothing to keep or to try again
				d.removeFiles(j)
			}
			return
		}
		j.Status = "processing"
	}))
	if err == nil {
		d.queue <- id
	} else {
		d.alertJob(id, alertFailed, "recording failed")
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
