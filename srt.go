package main

import (
	"strconv"
	"strings"
)

// cue is one caption: from S to E seconds into the recording.
type cue struct {
	S float64 `json:"s"`
	E float64 `json:"e"`
	T string  `json:"t"`
}

// parseSRT reads SubRip captions; blocks it cannot read are skipped.
func parseSRT(s string) []cue {
	out := []cue{}
	for _, block := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n\n") {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		for i, l := range lines {
			a, b, ok := strings.Cut(l, "-->")
			if !ok {
				continue
			}
			st, e1 := srtTime(a)
			en, e2 := srtTime(b)
			text := strings.TrimSpace(strings.Join(lines[i+1:], "\n"))
			if e1 && e2 && text != "" && len(out) < 20000 {
				out = append(out, cue{S: st, E: en, T: text})
			}
			break
		}
	}
	return out
}

// srtTime reads "01:02:03,456" (or with a dot).
func srtTime(s string) (float64, bool) {
	s = strings.Fields(strings.TrimSpace(s) + " x")[0]
	h, rest, ok1 := strings.Cut(strings.Replace(s, ",", ".", 1), ":")
	m, sec, ok2 := strings.Cut(rest, ":")
	hv, e1 := strconv.Atoi(h)
	mv, e2 := strconv.Atoi(m)
	sv, e3 := strconv.ParseFloat(sec, 64)
	if !ok1 || !ok2 || e1 != nil || e2 != nil || e3 != nil {
		return 0, false
	}
	return float64(hv*3600+mv*60) + sv, true
}
