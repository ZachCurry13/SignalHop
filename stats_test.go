package main

import "testing"

func TestParseSource(t *testing.T) {
	v, a := parseSource([]string{
		"[info]   Stream #0:0[0x31]: Video: mpeg2video (Main), yuv420p(tv, top first), 1920x1080 [SAR 1:1 DAR 16:9], 29.97 fps, 29.97 tbr, 90k tbn",
		"[info]   Stream #0:1[0x34](eng): Audio: ac3, 48000 Hz, 5.1(side), fltp, 384 kb/s",
		"[info]   Stream #0:2[0x35](spa): Audio: ac3 ([129][0][0][0] / 0x0081), 48000 Hz, stereo, fltp, 192 kb/s",
	})
	if v == nil || v.Codec != "mpeg2video" || v.Width != 1920 || v.Height != 1080 || !v.Interlaced || v.FPS != 29.97 {
		t.Fatalf("video = %+v", v)
	}
	if len(a) != 2 || a[0].Channels != "5.1(side)" || a[0].Kbps != 384 || a[0].Lang != "eng" || a[1].Channels != "stereo" || a[1].Hz != 48000 {
		t.Fatalf("audio = %+v", a)
	}
}
