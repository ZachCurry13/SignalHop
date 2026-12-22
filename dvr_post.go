package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// process turns a finished recording into its library file: it finds the ads and marks,
// converts, checks the result, and only then moves it into the library.
func (d *dvr) process(ctx context.Context, id string) error {
	var j job
	var set dvrSettings
	d.store.read(func(db *dvrDB) {
		if x := db.job(id); x != nil {
			j = *x
		}
		set = db.Settings
	})
	if j.Status != "processing" {
		return nil // deleted while it waited its turn
	}
	if j.Raw == "" {
		return errors.New("nothing was recorded")
	}
	raw := filepath.Join(d.work, j.Raw)
	st, err := os.Stat(raw)
	if err != nil {
		return fmt.Errorf("the original broadcast file is missing: %w", err)
	}
	length, err := probeDuration(ctx, raw)
	if err != nil {
		return fmt.Errorf("the recording cannot be read: %w", err)
	}
	ads, err := detectAds(ctx, raw)
	if err != nil {
		log.Printf("recording %s: ad detection failed: %v", id, err) // optional; carry on
	}
	if free := d.freeSpace(); free >= 0 && free < st.Size() {
		return fmt.Errorf("not enough free space to convert (%d MB free)", free>>20)
	}
	audio := audioStreams(ctx, raw)
	cut := set.Format == "av1" && set.CutAds && len(ads) > 0
	var intro, credits []float64
	chap := ""
	if !cut {
		intro, credits = d.markEpisode(ctx, &j, raw, ads)
		if ms := marksOf(ads, intro, credits); len(ms) > 0 {
			chap = filepath.Join(d.work, "tmp", id+".chapters")
			defer os.Remove(chap)
			if chapters(chap, length, ms) != nil {
				chap = ""
			}
		}
	}
	tmp := filepath.Join(d.work, "tmp", id+".mkv")
	defer os.Remove(tmp)
	if err := d.export(ctx, raw, tmp, set.Format, audio, ads, cut, chap); err != nil {
		return err
	}
	want := length
	if cut {
		want -= adTotal(ads)
		ads = nil // the library copy has none left
	}
	got, err := probeDuration(ctx, tmp)
	if err == nil && got < want*0.9 { // a restart mid-recording leaves gaps that converting closes (dvr_gaps.go)
		if gaps, gerr := recordingGaps(ctx, raw); gerr == nil && gaps > 0 {
			log.Printf("recording %s: %.0f s of gaps (SignalHop was down), left out of the length check", id, gaps)
			want -= gaps
		}
	}
	if err != nil || got < want*0.9 {
		return fmt.Errorf("the converted file is too short (%.0f of %.0f s); conversion failed", got, want)
	}
	srt := filepath.Join(d.work, "tmp", id+".srt")
	defer os.Remove(srt)
	if !cut {
		captions(ctx, raw, srt)
	}
	if ctx.Err() != nil {
		return ctx.Err() // stopped: nothing has reached the library yet
	}
	final, saved := d.place(&j, set)
	if err := os.MkdirAll(filepath.Dir(final), 0o777); err != nil { // the umask decides; media servers must read these
		return fmt.Errorf("cannot save in the library: %w", err)
	}
	if err := moveFile(tmp, final); err != nil {
		return fmt.Errorf("cannot save in the library: %w", err)
	}
	if !cut {
		if err := moveFile(srt, strings.TrimSuffix(final, ".mkv")+".en.srt"); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("recording %s: captions not saved: %v", id, err)
		}
		writeEDL(final, ads, intro, credits)
	}
	size := int64(0)
	if fi, err := os.Stat(final); err == nil {
		size = fi.Size()
	}
	err = d.store.update(func(db *dvrDB) {
		if x := db.job(id); x != nil {
			if x.Status != "processing" {
				x.Error = "" // a deletion that came too late to stop this
			}
			x.Status, x.File, x.Size, x.Length, x.Ads = "done", saved, size, got, ads
			x.Intro, x.Credits, x.Cut = intro, credits, cut
		}
	})
	saveIgnoringDamage(err)
	if err == nil && !set.KeepOriginal { // the broadcast file goes only once the saved list points to the library copy
		os.Remove(raw)
		saveIgnoringDamage(d.store.update(func(db *dvrDB) {
			if x := db.job(id); x != nil {
				x.Raw = ""
			}
		}))
	}
	log.Printf("recording %s: saved as %s", id, saved)
	d.alertJob(id, alertSaved, "recording saved")
	d.queueCaptions(id)
	d.refreshLibrary()
	d.cleanup(time.Now())
	return nil
}

// export writes the library copy: AV1 (smaller) or the broadcast as is.
func (d *dvr) export(ctx context.Context, raw, out, format string, audio []int, ads [][2]float64, cut bool, chap string) error {
	d.mu.Lock()
	hw := d.av1HW
	d.mu.Unlock()
	if format == "av1" && hw {
		if err := runLow(ctx, exportArgs(raw, out, format, audio, ads, cut, true, chap)); err == nil {
			return nil
		}
		log.Printf("AV1 on the GPU failed; converting on the CPU instead")
	}
	return runLow(ctx, exportArgs(raw, out, format, audio, ads, cut, false, chap))
}

// chap, when set, is a chapter file (dvr_marks.go) to put in the library copy.
func exportArgs(raw, out, format string, audio []int, ads [][2]float64, cut, hw bool, chap string) []string {
	args := []string{"-hide_banner", "-nostats", "-loglevel", "error", "-y"}
	if hw {
		args = append(args, "-vaapi_device", vaapiDevice)
	}
	args = append(args, probeMore...)
	args = append(args, "-i", raw)
	if chap != "" {
		args = append(args, "-f", "ffmetadata", "-i", chap, "-map_chapters", "1")
	}
	args = append(args, "-map", "0:v:0")
	for _, i := range audio {
		args = append(args, "-map", "0:"+strconv.Itoa(i))
	}
	if format != "av1" {
		return append(args, "-c", "copy", "-f", "matroska", out)
	}
	vf, af := "yadif=deint=interlaced", ""
	if cut {
		keep := "not(" + adExpr(ads) + ")"
		vf += ",select='" + keep + "',setpts=N/FRAME_RATE/TB"
		af = "aselect='" + keep + "',asetpts=N/SR/TB"
	}
	if hw {
		args = append(args, "-vf", vf+",format=nv12,hwupload", "-c:v", "av1_vaapi", "-b:v", "4M", "-maxrate", "6M", "-bufsize", "8M")
	} else {
		args = append(args, "-vf", vf, "-c:v", "libsvtav1", "-preset", "8", "-crf", "32", "-pix_fmt", "yuv420p")
	}
	if af != "" {
		args = append(args, "-af", af, "-c:a", "ac3", "-b:a", "384k")
	} else {
		args = append(args, "-c:a", "copy")
	}
	return append(args, "-f", "matroska", out)
}
