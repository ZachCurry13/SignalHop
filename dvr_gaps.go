package main

import (
	"bufio"
	"context"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// A recording that SignalHop restarted during has a gap: the broadcast's clock jumps
// ahead by the time it was down. ffmpeg closes jumps over 10 seconds when converting,
// so the converted file is shorter than the original's first-to-last time by the gaps.

const gapAtLeast = 10.0 // seconds; ffmpeg's own threshold for MPEG-TS timestamp jumps

// gapTotal adds up forward jumps of at least gapAtLeast seconds in packet times.
func gapTotal(times []float64) float64 {
	total := 0.0
	for i := 1; i < len(times); i++ {
		if d := times[i] - times[i-1]; d >= gapAtLeast {
			total += d
		}
	}
	return total
}

// recordingGaps reads the video packet times of a broadcast file and adds up its gaps.
func recordingGaps(ctx context.Context, path string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "packet=pts_time", "-of", "csv=p=0", path)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	var times []float64
	sc := bufio.NewScanner(io.LimitReader(out, 256<<20))
	for sc.Scan() {
		if t, err := strconv.ParseFloat(strings.Trim(sc.Text(), ", "), 64); err == nil {
			times = append(times, t)
		}
	}
	if err := cmd.Wait(); err != nil {
		return 0, err
	}
	return gapTotal(times), nil
}
