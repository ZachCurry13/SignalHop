package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Clips: a part of live TV (from the rewind buffer) or of a saved recording, cut out
// as its own MP4, which phones, WhatsApp and text messages all play.
// One clip is made at a time; a clip is at most maxClip seconds.
var clipping = make(chan struct{}, 1)

const maxClip = 30 * 60

// liveChunks lists the buffered chunk files that cover from..to seconds behind the
// newest chunk (from is the older edge), and how many seconds they add up to.
func (s *session) liveChunks(from, to float64) ([]string, float64, error) {
	s.ts.mu.Lock()
	defer s.ts.mu.Unlock()
	if err := s.scan(); err != nil {
		return nil, 0, err
	}
	oldest := max(s.ts.pruned, s.ts.latest-max(s.keep, 6)+1, 0)
	var files []string
	var back, total float64
	for n := s.ts.latest; n >= oldest; n-- {
		end := back
		back += s.dur(n)
		if back <= to {
			continue
		}
		if end >= from {
			break
		}
		files = append([]string{filepath.Join(s.dir, fmt.Sprintf("seg%05d.ts", n))}, files...)
		total += s.dur(n)
	}
	if len(files) == 0 {
		return nil, 0, errors.New("that part is no longer kept")
	}
	return files, total, nil
}

// makeClip runs ffmpeg with args into a temp file, moves it into the Clips folder
// and adds it to the list as a finished recording.
func (d *dvr) makeClip(ctx context.Context, title, channel string, startedAt int64, input []string) (*job, error) {
	select {
	case clipping <- struct{}{}:
		defer func() { <-clipping }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := os.MkdirAll(filepath.Join(d.work, "tmp"), 0o700); err != nil {
		return nil, err
	}
	id := newJobID()
	tmp := filepath.Join(d.work, "tmp", id+".mp4")
	defer os.Remove(tmp)
	args := append([]string{"-hide_banner", "-loglevel", "error", "-y"}, input...)
	if runLow(ctx, append(args, "-movflags", "+faststart", "-f", "mp4", tmp)) != nil {
		return nil, errors.New("the clip could not be made")
	}
	length, err := probeDuration(ctx, tmp)
	if err != nil || length < 0.5 {
		return nil, errors.New("the clip came out empty")
	}
	dir := filepath.Join(d.dir, "Clips")
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return nil, err
	}
	name := freeName(dir, cleanName(title)+" - "+time.Unix(startedAt, 0).Format("2006-01-02 15.04")+".mp4")
	if err := moveFile(tmp, filepath.Join(dir, name)); err != nil {
		return nil, err
	}
	j := &job{ID: id, Channel: channel, Start: startedAt, End: startedAt + int64(length), show: show{Title: cleanName(title)},
		Status: "done", File: filepath.Join("Clips", name), Length: length}
	if fi, err := os.Stat(filepath.Join(dir, name)); err == nil {
		j.Size = fi.Size()
	}
	return j, d.store.update(func(db *dvrDB) { db.Jobs = append(db.Jobs, j) })
}

// clipLive saves from..to seconds behind live of a viewing session.
func (d *dvr) clipLive(ctx context.Context, s *session, from, to float64, title string) (*job, error) {
	files, total, err := s.liveChunks(from, to)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(d.work, "tmp"), 0o700); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(filepath.Join(d.work, "tmp"), "clip")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	var b strings.Builder
	var size int64
	for _, f := range files {
		// Links of our own: the chunks stay when the viewer leaves or the buffer moves on.
		if own := filepath.Join(dir, filepath.Base(f)); os.Link(f, own) == nil {
			f = own
		}
		if fi, err := os.Stat(f); err == nil {
			size += fi.Size()
			fmt.Fprintf(&b, "file '%s'\n", strings.ReplaceAll(f, "'", `'\''`))
		}
	}
	if free := d.freeSpace(); free >= 0 && free < size {
		return nil, fmt.Errorf("not enough free space (%d MB free)", free>>20)
	}
	list := filepath.Join(dir, "list.txt")
	if err := os.WriteFile(list, []byte(b.String()), 0o600); err != nil {
		return nil, err
	}
	began := time.Now().Add(-time.Duration((to + total) * float64(time.Second))).Unix()
	return d.makeClip(ctx, title, s.channel, began, []string{"-f", "concat", "-safe", "0", "-i", list,
		"-map", "0:v:0?", "-map", "0:a:0?", "-c:v", "copy", "-c:a", "aac", "-b:a", "128k"})
}

// clipFile cuts from..to seconds out of a finished recording. It re-encodes (H.264),
// so the cut is exact and the result plays on any phone, whatever the library holds.
func (d *dvr) clipFile(ctx context.Context, id string, from, to float64, title string) (*job, error) {
	path, growing, err := d.source(id)
	if err == nil && growing {
		err = errors.New("this recording is still being made; cut it when it is done")
	}
	if err != nil {
		return nil, err
	}
	var channel string
	var start int64
	d.store.read(func(db *dvrDB) {
		if j := db.job(id); j != nil {
			channel, start = j.Channel, j.Start
			if title == "" {
				title = j.Title
			}
		}
	})
	return d.makeClip(ctx, title, channel, start+int64(from), []string{"-ss", fmt.Sprintf("%.2f", from), "-i", path,
		"-t", fmt.Sprintf("%.2f", to-from), "-map", "0:v:0?", "-map", "0:a:0?", "-vf", "yadif=deint=interlaced", "-c:v", "libx264", "-preset", "veryfast",
		"-crf", "23", "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "128k"})
}

func registerClip(mux *http.ServeMux, d *dvr) {
	mux.HandleFunc("POST /api/clip", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Session, ID, Title, Pin string
			From, To                float64 // live: seconds behind live, From is the older edge; recording: seconds into it, From < To
		}
		if !readBody(w, r, &req) {
			return
		}
		title := userText(req.Title)
		span := req.To - req.From
		if req.Session != "" {
			span = req.From - req.To
		}
		if req.From < 0 || req.To < 0 || span < 1 || span > maxClip {
			jsonError(w, http.StatusBadRequest, "pick at least 1 second and at most 30 minutes")
			return
		}
		// Not tied to the request: a phone that locks its screen meanwhile still gets its clip.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Minute+2*time.Duration(span)*time.Second)
		defer cancel()
		var j *job
		var err error
		switch {
		case req.Session != "":
			s := d.m.get(req.Session)
			if s == nil {
				jsonError(w, http.StatusNotFound, "that viewing has ended")
				return
			}
			if title == "" {
				if title, _ = d.showAt(s.channel, time.Now().Unix()-int64(req.From)); title == "" {
					title = "Channel " + s.channel
				}
			}
			j, err = d.clipLive(ctx, s, req.From, req.To, title)
		case jobIDRe.MatchString(req.ID):
			if err := locks.allowPlay(playRequest{Recording: req.ID, Pin: req.Pin}, d); err != nil {
				jsonError(w, http.StatusForbidden, err.Error())
				return
			}
			j, err = d.clipFile(ctx, req.ID, req.From, req.To, title)
		default:
			jsonError(w, http.StatusBadRequest, "nothing to cut")
			return
		}
		if err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": j.ID, "length": j.Length})
	})
}
