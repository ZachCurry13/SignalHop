package main

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"math/bits"
	"math/cmplx"
	"os/exec"
	"strconv"
)

// Sound fingerprints, to find what two episodes of a show share: the theme song
// and the end music. Each 32 ms of sound becomes 16 bits saying how the loudness
// of neighboring pitch bands changed. The idea is Haitsma and Kalker's, as used by
// audio-matching tools; it ignores volume and is cheap to compare.

const (
	printRate  = 8000
	printFrame = 2048 // samples per frame
	printHop   = 256  // 32 ms: two recordings line up within 16 ms
	printStep  = float64(printHop) / printRate
)

// silentPrint marks frames too quiet to compare: silence matches all silence.
const silentPrint = math.MaxUint32

// audioPrint fingerprints dur seconds of a file's sound, starting at from.
func audioPrint(ctx context.Context, path string, from, dur float64) ([]uint32, error) {
	cmd := exec.CommandContext(ctx, "nice", "-n", "15", "ffmpeg", "-hide_banner", "-loglevel", "error",
		"-ss", strconv.FormatFloat(max(0, from), 'f', 2, 64), "-t", strconv.FormatFloat(dur, 'f', 2, 64),
		"-i", path, "-map", "0:a:0", "-vn", "-ac", "1", "-ar", strconv.Itoa(printRate), "-f", "s16le", "-")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(out, int64(dur+5)*printRate*2))
	if werr := cmd.Wait(); err == nil && werr != nil {
		err = werr
	}
	if err != nil {
		return nil, err
	}
	if len(raw) < printFrame*2 {
		return nil, errors.New("no sound")
	}
	samples := make([]float64, len(raw)/2)
	for i := range samples {
		samples[i] = float64(int16(binary.LittleEndian.Uint16(raw[2*i:])))
	}
	return fingerprint(samples), nil
}

// bandEdges: 17 bands, evenly spaced in pitch between 250 Hz and 3 kHz.
var bandEdges = func() []int {
	e := make([]int, 18)
	for i := range e {
		hz := 250 * math.Pow(3000.0/250, float64(i)/17)
		e[i] = int(hz * printFrame / printRate)
	}
	return e
}()

func fingerprint(s []float64) []uint32 {
	window := make([]float64, printFrame)
	for i := range window {
		window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/printFrame)
	}
	var prints []uint32
	var prev []float64
	buf := make([]complex128, printFrame)
	for at := 0; at+printFrame <= len(s); at += printHop {
		loud := 0.0
		for i := range buf {
			buf[i] = complex(s[at+i]*window[i], 0)
			loud += s[at+i] * s[at+i]
		}
		fft(buf)
		band := make([]float64, 17)
		for b := range band {
			for k := bandEdges[b]; k < bandEdges[b+1]; k++ {
				band[b] += cmplx.Abs(buf[k])
			}
		}
		var p uint32
		for b := 0; b < 16 && prev != nil; b++ {
			if (band[b]-band[b+1])-(prev[b]-prev[b+1]) > 0 {
				p |= 1 << b
			}
		}
		if math.Sqrt(loud/printFrame) < 100 { // about -50 dB
			p = silentPrint
		}
		prints = append(prints, p)
		prev = band
	}
	return prints
}

// fft is an in-place radix-2 transform; len(a) must be a power of two.
func fft(a []complex128) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			t := complex(1, 0)
			for k := 0; k < size/2; k++ {
				u, v := a[start+k], a[start+k+size/2]*t
				a[start+k], a[start+k+size/2] = u+v, u-v
				t *= w
			}
		}
	}
}

// sharedRun finds the longest stretch where a and b sound alike, at any shift
// between them. It returns where it starts in each, in frames, and its length.
// Frames are compared one second at a time: alike means at most a quarter of the
// bits differ, where unrelated sound differs in about half.
func sharedRun(a, b []uint32) (atA, atB, length int) {
	const w = 32 // frames in a second
	for shift := -len(b) + w; shift <= len(a)-w; shift++ {
		lo, hi := max(0, shift), min(len(a), len(b)+shift)
		errs, valid, start := 0, 0, -1
		for i := lo; i < hi; i++ {
			if x, y := a[i], b[i-shift]; x != silentPrint && y != silentPrint {
				errs += bits.OnesCount32(x ^ y)
				valid++
			}
			if i-lo >= w { // drop the frame leaving the window
				if x, y := a[i-w], b[i-w-shift]; x != silentPrint && y != silentPrint {
					errs -= bits.OnesCount32(x ^ y)
					valid--
				}
			}
			if i-lo < w-1 {
				continue
			}
			if valid >= w/2 && errs*4 <= valid*16 {
				if start < 0 {
					start = i - w + 1
				}
				if run := i - start + 1; run > length {
					atA, atB, length = start, start-shift, run
				}
			} else {
				start = -1
			}
		}
	}
	return
}
