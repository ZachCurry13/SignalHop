package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

// conversion is the recording the worker has in hand.
type conversion struct {
	id     string
	cancel context.CancelFunc
	done   chan struct{}
}

// worker handles finished recordings one at a time, so conversion never
// competes with itself for the CPU.
func (d *dvr) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-d.queue:
			d.convert(ctx, id)
		}
	}
}

// convert handles one recording. When it is stopped nothing is reported: a restart leaves
// it "processing", so the next start does it again, and a deletion takes it away.
func (d *dvr) convert(ctx context.Context, id string) {
	ctx, cancel := context.WithCancel(ctx)
	c := &conversion{id: id, cancel: cancel, done: make(chan struct{})}
	d.mu.Lock()
	d.conv = c
	d.mu.Unlock()
	defer close(c.done)
	defer cancel()
	err := d.safeProcess(ctx, id)
	if err == nil || ctx.Err() != nil {
		return
	}
	log.Printf("recording %s: %v", id, err)
	saveIgnoringDamage(d.store.update(func(db *dvrDB) {
		if j := db.job(id); j != nil {
			j.Status, j.Error = "failed", err.Error()+"."
			if _, gone := os.Stat(filepath.Join(d.work, j.Raw)); j.Raw != "" && gone == nil {
				j.Error += " The original broadcast file is kept."
			}
		}
	}))
	d.alertJob(id, alertFailed, "recording failed")
}

// safeProcess turns a crash while converting into a failed recording instead of a stopped app.
func (d *dvr) safeProcess(ctx context.Context, id string) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("internal error: %v", p)
		}
	}()
	return d.process(ctx, id)
}

// stopConverting ends a recording's conversion, if it is the one under way. False means it
// did not stop in time: its file is being copied to another disk.
func (d *dvr) stopConverting(id string) bool {
	d.mu.Lock()
	c := d.conv
	d.mu.Unlock()
	if c == nil || c.id != id {
		return true
	}
	c.cancel()
	select {
	case <-c.done:
		return true
	case <-time.After(20 * time.Second):
		return false
	}
}
