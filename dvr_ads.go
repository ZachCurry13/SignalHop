package main

import (
	"bufio"
	"context"
	"io"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
)

// Ad detection (experimental). US broadcasts put a short black, silent moment
// around each ad. Several such moments 10 s to about 2 min apart make an ad break;
// a show's own scenes run longer between them. This is the core idea behind
// tools such as Comskip, without their extra checks, so expect some misses.

var (
	blackRe   = regexp.MustCompile(`black_start:([\d.]+) black_end:([\d.]+)`)
	silenceRe = regexp.MustCompile(`silence_(start|end): ([\d.]+)`)
)

const (
	adGapMin   = 10.0  // seconds between break marks inside an ad block
	adGapMax   = 130.0 // longer than this and it is the show
	adBlockMin = 45.0
	adBlockMax = 420.0
)

// detectAds runs ffmpeg over a recording and returns ad blocks as [start, end] seconds.
func detectAds(ctx context.Context, path string) ([][2]float64, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-nostats", "-i", path,
		"-map", "0:v:0", "-map", "0:a:0", "-vf", "scale=320:-2,blackdetect=d=0.08:pix_th=0.10",
		"-af", "silencedetect=noise=-45dB:d=0.15", "-f", "null", "-")
	out, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := startLow(cmd); err != nil {
		return nil, err
	}
	marks := breakMarks(out)
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	return adBlocks(marks), nil
}

// breakMarks reads ffmpeg's log and returns the middle of each black moment that overlaps silence.
func breakMarks(r io.Reader) []float64 {
	type span struct{ a, b float64 }
	var blacks, silences []span
	open := -1.0
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if m := blackRe.FindStringSubmatch(line); m != nil {
			a, _ := strconv.ParseFloat(m[1], 64)
			b, _ := strconv.ParseFloat(m[2], 64)
			blacks = append(blacks, span{a, b})
		}
		if m := silenceRe.FindStringSubmatch(line); m != nil {
			t, _ := strconv.ParseFloat(m[2], 64)
			if m[1] == "start" {
				open = t
			} else if open >= 0 {
				silences = append(silences, span{open, t})
				open = -1
			}
		}
	}
	var marks []float64
	for _, b := range blacks {
		for _, s := range silences {
			if b.a <= s.b+0.3 && s.a <= b.b+0.3 { // overlap, allowing for a few frames of drift
				marks = append(marks, (b.a+b.b)/2)
				break
			}
		}
	}
	sort.Float64s(marks)
	return marks
}

// adBlocks groups break marks into ad blocks.
func adBlocks(marks []float64) [][2]float64 {
	var blocks [][2]float64
	for i := 0; i < len(marks); {
		j := i
		for j+1 < len(marks) && marks[j+1]-marks[j] <= adGapMax {
			if marks[j+1]-marks[j] < adGapMin { // the same break seen twice
				marks = append(marks[:j+1], marks[j+2:]...)
				continue
			}
			j++
		}
		if n := marks[j] - marks[i]; j > i && n >= adBlockMin && n <= adBlockMax {
			blocks = append(blocks, [2]float64{marks[i], marks[j]})
		}
		i = j + 1
	}
	return blocks
}
