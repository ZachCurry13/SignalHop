package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Live captions, for a channel that sends none: every few seconds the newest sound
// goes to Whisper and the page shows the words, about 10 seconds behind the picture.
// They stop by themselves when nobody asks for them, and when Whisper here cannot
// keep up with live TV.

type liveCap struct {
	mu     sync.Mutex
	lines  []string
	note   string
	polled atomic.Int64 // unix seconds the page last asked
	left   atomic.Bool  // stopped because nobody asked; asking again starts anew
}

func (c *liveCap) get() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	return map[string]any{"lines": c.lines, "note": c.note}
}

func (c *liveCap) set(line, note string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if line != "" {
		c.lines = append(c.lines, line)
		if len(c.lines) > 2 {
			c.lines = c.lines[len(c.lines)-2:]
		}
	}
	c.note = note
}

// newSegments lists the finished HLS segments after last (the newest may still be
// written), at most max of them.
func newSegments(dir, last string, max int) []string {
	all, _ := filepath.Glob(filepath.Join(dir, "seg*.ts"))
	sort.Strings(all)
	if len(all) > 0 {
		all = all[:len(all)-1]
	}
	var out []string
	for _, p := range all {
		if filepath.Base(p) > last {
			out = append(out, p)
		}
	}
	if len(out) > max {
		out = out[len(out)-max:]
	}
	return out
}

// spoken joins the caption lines of an SRT, without Whisper's notes such as [BLANK_AUDIO].
func spoken(srt []byte) string {
	var words []string
	for _, c := range parseSRT(string(srt)) {
		t := strings.TrimSpace(c.T)
		if t == "" || (strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]")) || (strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")")) {
			continue
		}
		words = append(words, t)
	}
	return strings.Join(words, " ")
}

func registerLiveCaptions(mux *http.ServeMux, a *ai, m *manager) {
	var mu sync.Mutex
	on := map[string]*liveCap{}
	mux.HandleFunc("GET /api/live/captions", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("session")
		s := m.get(id)
		if s == nil || s.file {
			mu.Lock()
			delete(on, id)
			mu.Unlock()
			jsonError(w, http.StatusNotFound, "not watching live TV")
			return
		}
		conf := a.st.get().AI
		if !conf.Captions || (!conf.Local && conf.Whisper == "") {
			jsonError(w, http.StatusBadRequest, "AI captions are off")
			return
		}
		mu.Lock()
		c := on[id]
		if c == nil || c.left.Load() {
			c = &liveCap{note: "Listening…"}
			on[id] = c
			go a.captionLive(s, c)
		}
		mu.Unlock()
		c.polled.Store(time.Now().Unix())
		writeJSON(w, http.StatusOK, c.get())
	})
}

const liveChunk = 5 * time.Second

func (a *ai) captionLive(s *session, c *liveCap) {
	last, slow := "", 0
	tick := time.NewTicker(liveChunk)
	defer tick.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-tick.C:
		}
		if time.Now().Unix()-c.polled.Load() > 15 {
			c.left.Store(true) // the page stopped asking: CC off, another channel, or closed
			return
		}
		segs := newSegments(s.dir, last, 8)
		if len(segs) == 0 {
			continue
		}
		last = filepath.Base(segs[len(segs)-1])
		start := time.Now()
		text, err := a.hear(segs)
		if err != nil {
			c.set("", err.Error())
			continue
		}
		// 1 s segments: Whisper must hear them faster than they play, or it falls behind.
		if time.Since(start) > time.Duration(len(segs))*time.Second*3/2 {
			if slow++; slow >= 3 {
				c.set("", "Live captions stopped: Whisper on this hardware is slower than live TV.")
				return
			}
		} else {
			slow = 0
		}
		c.set(text, "")
	}
}

// hear turns HLS segments into words, taking its turn on the GPU.
func (a *ai) hear(segs []string) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(filepath.Dir(segs[0])), "livecc-*.wav")
	if err != nil {
		return "", err
	}
	wav := f.Name()
	f.Close()
	defer os.Remove(wav)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-i", "concat:"+strings.Join(segs, "|"),
		"-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", wav).Run(); err != nil {
		return "", nil // a segment was cleaned up meanwhile: try the next ones
	}
	tctx, tcancel := context.WithTimeout(ctx, 3*time.Second)
	done, err := a.take(tctx)
	tcancel()
	if err != nil {
		return "", errLiveBusy
	}
	defer done()
	conf := a.st.get().AI
	var srt []byte
	if conf.Local {
		srt, _, err = a.transcribeLocal(ctx, wav, 20*time.Second)
	} else {
		srt, err = a.transcribe(ctx, conf.Whisper, wav, 20*time.Second)
	}
	if err != nil {
		return "", err
	}
	return spoken(srt), nil
}

var errLiveBusy = errors.New("Waiting: the AI is busy with another job (captions for a recording).")
