package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// encodeOpts are one viewer's choices for a stream.
type encodeOpts struct {
	Quality string  // high, mobile, audio (sound only) or antenna (tune only, no video)
	Audio   int     // which audio track of the broadcast, from 0
	HW      bool    // VAAPI hardware encoding
	File    string  // play this recording instead of the tuner
	Start   float64 // seconds into File
	Follow  bool    // File is still being recorded
	Keep    int     // seconds of video kept for rewinding (see timeshift.go)
}

var qualities = map[string]bool{"high": true, "mobile": true, "audio": true, "antenna": true}

const vaapiDevice = "/dev/dri/renderD128"

func ffmpegArgs(src string, o encodeOpts, dir string) []string {
	args := []string{"-hide_banner", "-nostats", "-loglevel", "level+info",
		"-rw_timeout", "10000000", // give up after 10 s without data from the tuner
		"-probesize", "1000000", "-analyzeduration", "1000000"} // read 1 s, not 5 s, before starting
	if o.Quality == "antenna" {
		// Keeps the tuner locked on the channel for signal readings; nothing is encoded.
		// MPEG-TS output, unlike "null", needs no picture size, which 1 s of probing may not find.
		return append(args, "-i", src, "-map", "0", "-c", "copy", "-f", "mpegts", "-y", os.DevNull)
	}
	if o.HW && o.Quality != "audio" {
		args = append(args, "-vaapi_device", vaapiDevice)
	}
	if o.File != "" {
		if o.Follow {
			args = append(args, "-follow", "1") // keep reading as the recording grows
		}
		if o.Start > 0 {
			args = append(args, "-ss", fmt.Sprintf("%.1f", o.Start))
		}
		args = append(args, "-re") // real time, so the newest chunk is "now", as with live TV
	}
	if o.Quality == "audio" { // sound only: about 1/30th of the data of High
		return append(args, "-i", src, "-map", fmt.Sprintf("0:a:%d?", o.Audio), "-vn", "-c:a", "aac", "-b:a", "96k", "-ac", "2",
			"-f", "hls", "-hls_time", "1", "-hls_list_size", "6", "-hls_flags", hlsFlags(o),
			"-hls_segment_filename", filepath.Join(dir, "seg%05d.ts"), filepath.Join(dir, "index.m3u8"))
	}
	picture := "0:v:0"
	if o.File != "" {
		picture += "?" // a clip made while listening has sound only
	}
	args = append(args, "-i", src, "-map", picture, "-map", fmt.Sprintf("0:a:%d?", o.Audio))

	mobile := o.Quality == "mobile"
	filter := "yadif"
	if mobile {
		filter += ",scale=-2:720"
	}
	switch {
	case o.HW:
		args = append(args, "-vf", filter+",format=nv12,hwupload", "-c:v", "h264_vaapi")
	default:
		args = append(args, "-vf", filter, "-c:v", "libx264", "-preset", "veryfast")
	}
	switch {
	case mobile:
		args = append(args, "-b:v", "2800k", "-maxrate", "3000k", "-bufsize", "6000k")
	case o.HW:
		args = append(args, "-qp", "22")
	default:
		args = append(args, "-crf", "21")
	}
	audioRate := "192k"
	if mobile {
		audioRate = "128k"
	}
	return append(args,
		"-force_key_frames", "expr:gte(t,n_forced*1)", // a keyframe each second lets 1 s segments close on time
		"-c:a", "aac", "-b:a", audioRate, "-ac", "2",
		"-f", "hls", "-hls_time", "1", "-hls_list_size", "6", "-hls_flags", hlsFlags(o),
		"-hls_segment_filename", filepath.Join(dir, "seg%05d.ts"), filepath.Join(dir, "index.m3u8"))
}

// hlsFlags keeps old chunks when the viewer may rewind; timeshift.go deletes them later.
func hlsFlags(o encodeOpts) string {
	if o.Keep > 0 {
		return "temp_file"
	}
	return "delete_segments+temp_file"
}

func ffmpegCommand(ctx context.Context, src string, o encodeOpts, dir string) *exec.Cmd {
	return exec.CommandContext(ctx, "ffmpeg", ffmpegArgs(src, o, dir)...)
}

type audioTrack struct {
	Index int    `json:"index"`
	Label string `json:"label"`
}

// e.g. "[info]   Stream #0:2[0x35](spa): Audio: ac3 (...), 48000 Hz, stereo, fltp, 192 kb/s (visual impaired)"
var audioLineRe = regexp.MustCompile(`Stream #0:\d+(?:\[0x[0-9a-f]+\])?(?:\((\w+)\))?: Audio: `)

var languages = map[string]string{"eng": "English", "spa": "Spanish", "fre": "French", "fra": "French",
	"kor": "Korean", "vie": "Vietnamese", "chi": "Chinese", "zho": "Chinese", "por": "Portuguese", "ger": "German"}

func trackLabel(n int, lang string, line string) string {
	label := languages[lang]
	if label == "" && lang != "" && lang != "und" {
		label = strings.ToUpper(lang)
	}
	if label == "" {
		label = fmt.Sprintf("Track %d", n+1)
	}
	if strings.Contains(line, "visual impaired") || strings.Contains(line, "descriptions") {
		label += " (described video)"
	}
	return label
}

// ffNumbersRe is what differs between two ffmpeg messages of the same kind.
var ffNumbersRe = regexp.MustCompile(`0x[0-9a-f]+|\d+`)

// scanFFmpeg reads ffmpeg's log: it collects the input's audio tracks and passes
// only warnings and errors on to the container log, each kind once a minute: a weak
// signal repeats the same few hundreds of times.
// found gets the audio tracks and the input's stream lines (for stats.go).
func scanFFmpeg(r io.Reader, prefix string, found func([]audioTrack, []string)) {
	sc := bufio.NewScanner(r)
	var tracks []audioTrack
	var lines []string
	logged := map[string]time.Time{}
	inInput := false
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.Contains(line, "Input #0"):
			inInput = true
		case strings.Contains(line, "Output #0") && inInput:
			inInput = false
			found(tracks, lines)
		case inInput:
			if strings.Contains(line, "Stream #0:") && len(lines) < 20 {
				lines = append(lines, line)
			}
			if m := audioLineRe.FindStringSubmatch(line); m != nil {
				tracks = append(tracks, audioTrack{Index: len(tracks), Label: trackLabel(len(tracks), m[1], line)})
			}
		}
		// The level tag follows the source tag: "[mpegts @ 0x1] [error] ...".
		if strings.Contains(line, "[warning]") || strings.Contains(line, "[error]") || strings.Contains(line, "[fatal]") {
			if kind := ffNumbersRe.ReplaceAllString(line, "0"); time.Since(logged[kind]) > time.Minute {
				logged[kind] = time.Now()
				log.Printf("%s %s", prefix, line)
			}
		}
	}
	io.Copy(io.Discard, r)
}
