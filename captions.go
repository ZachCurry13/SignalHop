package main

// AI captions: a recording saved without captions (the broadcast sent none, or ad cutting
// left them out) has its sound sent to a Whisper server on the home network. The captions
// are saved beside it as <name>.en.srt, where the broadcast's own would be, so Plex,
// Jellyfin and Emby find them too.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (d *dvr) srtPath(j job) string {
	return filepath.Join(d.dir, strings.TrimSuffix(j.File, ".mkv")+".en.srt")
}

// queueCaptions lines a saved recording up for AI captions, when they are on and missing.
func (d *dvr) queueCaptions(id string) {
	if d.ai == nil || d.capQ == nil || !d.ai.st.get().AI.Captions {
		return
	}
	var j job
	d.store.read(func(db *dvrDB) {
		if x := db.job(id); x != nil {
			j = *x
		}
	})
	if j.File == "" {
		return
	}
	if _, err := os.Stat(d.srtPath(j)); err == nil {
		return // the broadcast's captions are there
	}
	d.setCaptions(id, "waiting")
	select {
	case d.capQ <- id:
	default:
		d.setCaptions(id, "") // queue full: Make captions in Recordings adds it later
	}
}

// resumeCaptions lines up again what a restart left waiting or half done.
func (d *dvr) resumeCaptions() {
	var ids []string
	d.store.read(func(db *dvrDB) {
		for _, j := range db.Jobs {
			if j.Captions == "waiting" || j.Captions == "making" {
				ids = append(ids, j.ID)
			}
		}
	})
	for _, id := range ids {
		d.setCaptions(id, "")
		d.queueCaptions(id)
	}
}

func (d *dvr) setCaptions(id, state string) {
	saveIgnoringDamage(d.store.update(func(db *dvrDB) {
		if x := db.job(id); x != nil {
			x.Captions = state
		}
	}))
}

// captionWorker makes captions one recording at a time.
func (d *dvr) captionWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-d.capQ:
			d.setCaptions(id, "making")
			err := d.makeCaptions(ctx, id)
			if ctx.Err() != nil {
				return // stopped by a restart: resumeCaptions takes it up again
			}
			if err != nil {
				log.Printf("recording %s: captions not made: %v", id, err)
				d.setCaptions(id, "failed")
			} else {
				d.setCaptions(id, "made")
			}
		}
	}
}

func (d *dvr) makeCaptions(ctx context.Context, id string) error {
	var j job
	d.store.read(func(db *dvrDB) {
		if x := db.job(id); x != nil {
			j = *x
		}
	})
	if j.File == "" {
		return errors.New("the recording is gone")
	}
	conf := d.ai.st.get().AI
	if conf.Whisper == "" && !conf.Local {
		return errors.New("no Whisper server set")
	}
	// 16 kHz mono sound is what Whisper reads: about 2 MB a minute.
	wav := filepath.Join(d.work, "tmp", id+".wav")
	defer os.Remove(wav)
	fctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	err := runLow(fctx, []string{"-hide_banner", "-loglevel", "error", "-y", "-i", filepath.Join(d.dir, j.File),
		"-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", wav})
	cancel()
	if err != nil {
		return fmt.Errorf("could not take the sound out: %w", err)
	}
	done, err := d.ai.take(ctx)
	if err != nil {
		return err
	}
	defer done()
	// Whisper on a GPU works several times faster than real time; allow real time plus 10 minutes.
	wait := time.Duration(j.Length)*time.Second + 10*time.Minute
	var srt []byte
	if conf.Local {
		srt, _, err = d.ai.transcribeLocal(ctx, wav, 3*wait) // on a processor it can take longer than the show
	} else {
		srt, err = d.ai.transcribe(ctx, conf.Whisper, wav, wait)
	}
	if err != nil {
		return err
	}
	out := d.srtPath(j)
	if err := os.WriteFile(out+".part", srt, 0o666); err != nil {
		return err
	}
	return os.Rename(out+".part", out)
}

// transcribe sends a sound file to a Whisper server and returns SRT captions. It speaks
// whisper.cpp's server (/inference) and the OpenAI-style one (/v1/audio/transcriptions)
// that most other Whisper servers offer.
func (a *ai) transcribe(ctx context.Context, addr, wav string, wait time.Duration) ([]byte, error) {
	var last error
	for _, path := range []string{"/inference", "/v1/audio/transcriptions"} {
		b, err := a.upload(ctx, addr+path, wav, wait)
		if err == nil && strings.Contains(string(b), "-->") {
			return b, nil
		}
		if err == nil {
			err = errors.New("the server's answer had no captions")
		}
		last = err
		if !strings.Contains(err.Error(), "404") && !strings.Contains(err.Error(), "405") {
			break // that server exists but failed; the other path will not help
		}
	}
	return nil, last
}

func (a *ai) upload(ctx context.Context, addr, wav string, wait time.Duration) ([]byte, error) {
	f, err := os.Open(wav)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	pr, pw := io.Pipe()
	defer pr.Close() // when nothing was sent (the server is down), this ends the writer below
	mw := multipart.NewWriter(pw)
	go func() { // streamed, so an hour of sound is never held in memory
		fields := map[string]string{"response_format": "srt", "temperature": "0", "model": "whisper-1", "language": "en"}
		for k, v := range fields {
			mw.WriteField(k, v)
		}
		part, err := mw.CreateFormFile("file", "sound.wav")
		if err == nil {
			_, err = io.Copy(part, f)
		}
		if err == nil {
			err = mw.Close()
		}
		pw.CloseWithError(err)
	}()
	return a.do(ctx, wait, "POST", addr, mw.FormDataContentType(), pr, 20<<20)
}
