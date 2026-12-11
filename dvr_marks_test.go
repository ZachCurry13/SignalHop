package main

import (
	"context"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// sound makes n seconds of tones that change every 150 ms, like music or speech.
func sound(seed int64, secs float64) []float64 {
	r := rand.New(rand.NewSource(seed))
	s := make([]float64, int(secs*printRate))
	var f1, f2 float64
	for i := range s {
		if i%1200 == 0 {
			f1, f2 = 250+r.Float64()*2700, 250+r.Float64()*2700
		}
		t := float64(i) / printRate
		s[i] = 3000*math.Sin(2*math.Pi*f1*t) + 2000*math.Sin(2*math.Pi*f2*t)
	}
	return s
}

func TestSharedSound(t *testing.T) {
	theme := sound(1, 20)
	a := append(append(sound(2, 40), theme...), sound(3, 60)...)
	b := append(sound(4, 95), make([]float64, 77)...) // off the frame grid
	noise := rand.New(rand.NewSource(5))
	for _, v := range theme {
		b = append(b, v*0.8+noise.NormFloat64()*150) // quieter, with broadcast noise
	}
	b = append(b, sound(6, 30)...)

	atA, atB, n := sharedRun(fingerprint(a), fingerprint(b))
	sa, sb, secs := float64(atA)*printStep, float64(atB)*printStep, float64(n)*printStep
	if math.Abs(sa-40) > 1.5 || math.Abs(sb-95) > 1.5 || secs < 17 || secs > 22 {
		t.Fatalf("theme found at %.1f s and %.1f s for %.1f s; want 40, 95, 20", sa, sb, secs)
	}
	if _, _, n := sharedRun(fingerprint(sound(7, 90)), fingerprint(sound(8, 90))); float64(n)*printStep > 3 {
		t.Fatalf("unrelated sound shares %.1f s", float64(n)*printStep)
	}
	if _, _, n := sharedRun(fingerprint(make([]float64, 80000)), fingerprint(make([]float64, 80000))); n != 0 {
		t.Fatalf("silence matched silence for %d frames", n)
	}
}

func TestMarkFiles(t *testing.T) {
	dir := ramDir(t)
	video := filepath.Join(dir, "Show - S01E01.mkv")
	writeEDL(video, [][2]float64{{600, 780}}, []float64{60, 90}, []float64{1700, 1760})
	edl, _ := os.ReadFile(filepath.Join(dir, "Show - S01E01.edl"))
	if string(edl) != "60.00\t90.00\t2\n600.00\t780.00\t3\n1700.00\t1760.00\t2\n" {
		t.Fatalf("edl:\n%s", edl)
	}
	chap := filepath.Join(dir, "c")
	if err := chapters(chap, 1800, marksOf([][2]float64{{600, 780}}, []float64{60, 90}, nil)); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(chap)
	for _, want := range []string{"START=0\nEND=60000\ntitle=Show", "START=60000\nEND=90000\ntitle=Intro", "START=600000\nEND=780000\ntitle=Ad break", "START=780000\nEND=1800000\ntitle=Show"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("chapters lack %q:\n%s", want, got)
		}
	}
	j := &job{Start: 1000, End: 2800, Began: 940}
	in, cr := windows(j)
	if in.from != 60 || cr.from != 1860-creditsLook {
		t.Errorf("windows: %+v %+v", in, cr)
	}
}

func TestAudioPrintFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg here")
	}
	f := filepath.Join(ramDir(t), "a.mkv")
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi", "-i", "sine=f=440:d=6", "-c:a", "ac3", f).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	p, err := audioPrint(context.Background(), f, 1, 3)
	if err != nil || len(p) < 80 || len(p) > 100 {
		t.Fatalf("got %d frames, %v; want about 3 s worth", len(p), err)
	}
}

func TestSaidSearch(t *testing.T) {
	d := &dvr{dir: ramDir(t)}
	d.store = openDVRStore(filepath.Join(d.dir, "dvr.json"))
	d.store.update(func(db *dvrDB) {
		db.Jobs = []*job{{ID: "a", Status: "done", File: "News.mkv"}, {ID: "b", Status: "done", File: "Other.mkv"}}
		db.Jobs[0].Title = "News"
	})
	os.WriteFile(filepath.Join(d.dir, "News.en.srt"), []byte("1\n00:01:05,000 --> 00:01:08,000\nThe city declared a Snow Emergency.\n\n2\n00:02:00,000 --> 00:02:02,000\nWeather next.\n"), 0o600)
	hits := d.said("snow emergency")
	if len(hits) != 1 || hits[0].ID != "a" || hits[0].At != 65 {
		t.Fatalf("hits: %+v", hits)
	}
	if cc := d.captioned([]job{*d.store.db.Jobs[0], *d.store.db.Jobs[1]}); !cc["a"] || cc["b"] {
		t.Fatalf("captioned: %v", cc)
	}
}
