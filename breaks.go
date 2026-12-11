package main

import (
	"bufio"
	"context"
	"io"
	"log"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// A live guess at ad breaks, for the score bar. US broadcasts put a short black, silent
// moment before, between and after ads (dvr_ads.go). Live, a start can't be told from an
// end, so: a mark means "in a break", and no new mark for breakHold means the game is
// back, since single ads run 15 to 60 s. It only listens to a channel someone already
// watches or records (never takes a tuner) and stops when the score bar stops asking.
const (
	breakHold = 65 * time.Second
	breakIdle = 60 * time.Second // no score request for this long: stop listening
)

var liveBreaks *breakWatch // set in main

type breakWatch struct {
	hub     *hub
	mu      sync.Mutex
	mark    map[string]time.Time // channel → last break mark
	asked   map[string]time.Time // channel → last score request
	running map[string]bool
}

func newBreakWatch(h *hub) *breakWatch {
	return &breakWatch{hub: h, mark: map[string]time.Time{}, asked: map[string]time.Time{}, running: map[string]bool{}}
}

// inBreak says whether the channel seems to be in an ad break, and starts listening if needed.
func (b *breakWatch) inBreak(channel string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.asked[channel] = time.Now()
	if !b.running[channel] {
		if t := b.hub.join(channel, "breaks"); t != nil {
			b.running[channel] = true
			go b.listen(channel, t)
		}
	}
	return time.Since(b.mark[channel]) < breakHold
}

func (b *breakWatch) wanted(channel string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return time.Since(b.asked[channel]) < breakIdle && b.hub.othersOn(channel, "breaks")
}

func (b *breakWatch) listen(channel string, t *tap) {
	ctx, cancel := context.WithCancel(context.Background())
	defer func() {
		cancel()
		t.Close()
		b.mu.Lock()
		delete(b.running, channel)
		b.mu.Unlock()
	}()
	go func() { // leave as soon as nobody else uses the tuner, so it is never held for this
		for ctx.Err() == nil {
			time.Sleep(time.Second)
			if !b.wanted(channel) {
				cancel()
			}
		}
	}()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-nostats", "-threads", "1", "-i", "pipe:0",
		"-map", "0:v:0", "-map", "0:a:0", "-vf", "scale=160:-2,blackdetect=d=0.08:pix_th=0.10",
		"-af", "silencedetect=noise=-45dB:d=0.15", "-f", "null", "-")
	cmd.Stdin = t
	out, err := cmd.StderrPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		log.Printf("score bar: break guess unavailable: %v", err)
		return
	}
	syscall.Setpriority(syscall.PRIO_PROCESS, cmd.Process.Pid, 15)
	watchMarks(io.LimitReader(out, 1<<30), func() {
		b.mu.Lock()
		b.mark[channel] = time.Now()
		b.mu.Unlock()
	})
	cmd.Wait()
}

// watchMarks calls mark for each black moment that overlaps silence, as ffmpeg logs them.
func watchMarks(r io.Reader, mark func()) {
	var blackA, blackB, silA, silB float64 = -1, -1, -1, -1
	silOpen := -1.0
	near := func(a, b, c, d float64) bool { return a >= 0 && c >= 0 && a <= d+0.3 && c <= b+0.3 }
	last := -10.0
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if m := blackRe.FindStringSubmatch(line); m != nil {
			blackA, _ = strconv.ParseFloat(m[1], 64)
			blackB, _ = strconv.ParseFloat(m[2], 64)
		} else if m := silenceRe.FindStringSubmatch(line); m != nil {
			v, _ := strconv.ParseFloat(m[2], 64)
			if m[1] == "start" {
				silOpen = v
				continue
			}
			silA, silB, silOpen = silOpen, v, -1
		} else {
			continue
		}
		hit := near(blackA, blackB, silA, silB) || (silOpen >= 0 && blackB >= silOpen-0.3)
		if hit && blackA-last > 2 { // one mark per black moment
			last = blackA
			mark()
		}
	}
}
