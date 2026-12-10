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

// worker handles finished recordings one at a time, so conversion never
// competes with itself for the CPU.
func (d *dvr) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-d.queue:
			if err := d.safeProcess(ctx, id); err != nil {
				log.Printf("recording %s: %v", id, err)
				saveIgnoringDamage(d.store.update(func(db *dvrDB) {
					if j := db.job(id); j != nil {
						j.Status, j.Error = "failed", err.Error()+" The original broadcast file is kept."
					}
				}))
				d.alertJob(id, alertFailed, "recording failed")
			}
		}
	}
}

// safeProcess turns a crash while converting into a failed recording instead of a stopped app.
func (d *dvr) safeProcess(ctx context.Context, id string) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("internal error: %v", p)
		}
	}()
	return d.process(ctx, id)
}

func (d *dvr) process(ctx context.Context, id string) error {
	var j job
	var set dvrSettings
	d.store.read(func(db *dvrDB) {
		if x := db.job(id); x != nil {
			j = *x
		}
		set = db.Settings
	})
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
	tmp := filepath.Join(d.work, "tmp", id+".mkv")
	defer os.Remove(tmp)
	if err := d.export(ctx, raw, tmp, set.Format, audio, ads, cut); err != nil {
		return err
	}
	want := length
	if cut {
		want -= adTotal(ads)
		ads = nil // the library copy has none left
	}
	got, err := probeDuration(ctx, tmp)
	if err != nil || got < want*0.9 {
		return fmt.Errorf("the converted file is too short (%.0f of %.0f s); conversion failed", got, want)
	}
	rel := freeName(d.dir, existingShow(d.dir, libraryPath(&j)))
	final := filepath.Join(d.dir, rel)
	if err := os.MkdirAll(filepath.Dir(final), 0o777); err != nil { // the umask decides; media servers must read these
		return err
	}
	if err := os.Rename(tmp, final); err != nil {
		return err
	}
	if !cut {
		captions(ctx, raw, strings.TrimSuffix(final, ".mkv")+".en.srt")
	}
	size := int64(0)
	if fi, err := os.Stat(final); err == nil {
		size = fi.Size()
	}
	keepRaw := set.KeepOriginal
	if !keepRaw {
		os.Remove(raw)
	}
	saveIgnoringDamage(d.store.update(func(db *dvrDB) {
		if x := db.job(id); x != nil {
			x.Status, x.File, x.Size, x.Length, x.Ads = "done", rel, size, got, ads
			if !keepRaw {
				x.Raw = ""
			}
		}
	}))
	log.Printf("recording %s: saved as %s", id, rel)
	d.alertJob(id, alertSaved, "recording saved")
	d.queueCaptions(id)
	d.refreshLibrary()
	d.cleanup(time.Now())
	return nil
}

// export writes the library copy: AV1 (smaller) or the broadcast as is.
func (d *dvr) export(ctx context.Context, raw, out, format string, audio []int, ads [][2]float64, cut bool) error {
	d.mu.Lock()
	hw := d.av1HW
	d.mu.Unlock()
	if format == "av1" && hw {
		if err := runLow(ctx, exportArgs(raw, out, format, audio, ads, cut, true)); err == nil {
			return nil
		}
		log.Printf("AV1 on the GPU failed; converting on the CPU instead")
	}
	return runLow(ctx, exportArgs(raw, out, format, audio, ads, cut, false))
}

func exportArgs(raw, out, format string, audio []int, ads [][2]float64, cut, hw bool) []string {
	args := []string{"-hide_banner", "-nostats", "-loglevel", "error", "-y"}
	if hw {
		args = append(args, "-vaapi_device", vaapiDevice)
	}
	args = append(args, probeMore...)
	args = append(args, "-i", raw, "-map", "0:v:0")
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
