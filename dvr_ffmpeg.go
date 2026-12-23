package main

// ffmpeg and ffprobe helpers for finished recordings.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func adExpr(ads [][2]float64) string {
	parts := make([]string, len(ads))
	for i, a := range ads {
		parts[i] = fmt.Sprintf("between(t,%.2f,%.2f)", a[0], a[1])
	}
	return strings.Join(parts, "+")
}

func adTotal(ads [][2]float64) float64 {
	t := 0.0
	for _, a := range ads {
		t += a[1] - a[0]
	}
	return t
}

// startLow starts a program at low CPU priority, so live viewers and recordings come first.
func startLow(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	syscall.Setpriority(syscall.PRIO_PROCESS, cmd.Process.Pid, 15)
	return nil
}

// tail keeps the end of a program's output, to log it when the program fails.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	t.b = t.b[max(0, len(t.b)-2048):]
	return len(p), nil
}

// runLow runs ffmpeg at low CPU priority; its last words go to the log when it fails.
func runLow(ctx context.Context, args []string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var out tail
	cmd.Stderr = &out
	err := startLow(cmd)
	if err == nil {
		err = cmd.Wait()
	}
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("ffmpeg: %v: %s", err, strings.TrimSpace(string(out.b)))
		}
		return fmt.Errorf("conversion failed: %w", err)
	}
	return nil
}

// captions saves the broadcast's closed captions as a subtitle file next to the video.
func captions(ctx context.Context, raw, out string) {
	if strings.ContainsAny(raw, `'\:`) {
		return // would need escaping inside ffmpeg's filter text; the work path never has these
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi",
		"-i", "movie='"+raw+"'[out0+subcc]", "-map", "0:s?", "-c:s", "srt", out)
	err := startLow(cmd)
	if err == nil {
		err = cmd.Wait()
	}
	if fi, e := os.Stat(out); err != nil || e != nil || fi.Size() == 0 {
		os.Remove(out) // no captions in this broadcast
	}
}

// probeMore reads further into a recording before starting: it may begin mid-broadcast.
var probeMore = []string{"-probesize", "50M", "-analyzeduration", "30M"}

// audioStreams lists the audio tracks that carry sound. Broadcasts sometimes
// announce a track that stays empty, and an empty track stops the conversion.
func audioStreams(ctx context.Context, path string) []int {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	args := append([]string{"-v", "error"}, probeMore...)
	out, err := exec.CommandContext(ctx, "ffprobe", append(args, "-select_streams", "a",
		"-show_entries", "stream=index,sample_rate", "-of", "csv=p=0", path)...).Output()
	if err != nil {
		return nil
	}
	var ids []int
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Split(line, ",")
		if len(f) == 2 && f[1] != "0" {
			if n, err := strconv.Atoi(f[0]); err == nil {
				ids = append(ids, n)
			}
		}
	}
	return ids
}

func probeDuration(ctx context.Context, path string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration",
		"-of", "csv=p=0", path).Output()
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
}

// freeName adds " (2)", " (3)"... when a file of that name already exists.
func freeName(root, rel string) string {
	ext := filepath.Ext(rel)
	base := strings.TrimSuffix(rel, ext)
	for i := 1; ; i++ {
		name := rel
		if i > 1 {
			name = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		if _, err := os.Stat(filepath.Join(root, name)); errors.Is(err, os.ErrNotExist) {
			return name
		}
	}
}
