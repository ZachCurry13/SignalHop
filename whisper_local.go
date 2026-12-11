package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Built-in Whisper: whisper.cpp's command-line program, compiled into the x86-64
// image, with its small English model kept in /config/models. The model is
// downloaded only when asked, and checked against whisper.cpp's published SHA-1.

const (
	whisperBin = "whisper-cli"
	modelName  = "ggml-small.en.bin"
	modelMB    = 466
)

// vars, so tests can point them at a local test server.
var (
	modelURL  = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/" + modelName
	modelSHA1 = "db8a495a91d927739e50b3fc1cc4c6b8f6c2d022"
	modelMax  = int64(600 << 20)
)

func (a *ai) modelPath() string { return filepath.Join(filepath.Dir(a.st.path), "models", modelName) }

// localState is what the page shows about the built-in engine.
func (a *ai) localState() map[string]any {
	_, err := exec.LookPath(whisperBin)
	_, merr := os.Stat(a.modelPath())
	return map[string]any{"available": err == nil, "model": merr == nil, "modelMB": modelMB,
		"fetching": a.fetching.Load(), "note": a.localNote.Load(), "saves": a.st.saves()}
}

// fetchModel downloads the speech model in the background, once at a time.
func (a *ai) fetchModel() {
	if !a.fetching.CompareAndSwap(false, true) {
		return
	}
	defer a.fetching.Store(false)
	a.got.Store(0)
	err := a.download(context.Background())
	if err != nil {
		log.Printf("Speech model download failed: %v", err)
		a.localNote.Store("Download failed: " + err.Error())
		return
	}
	a.localNote.Store("Speech model ready.")
}

func (a *ai) download(ctx context.Context) error {
	if !a.st.saves() {
		return errors.New("SignalHop has no writable /config folder to keep the model in")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", modelURL, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the model site answered %s", resp.Status)
	}
	path := a.modelPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.Create(path + ".part")
	if err != nil {
		return err
	}
	defer os.Remove(path + ".part")
	h := sha1.New()
	n, err := io.Copy(io.MultiWriter(f, h, progress{a}), io.LimitReader(resp.Body, modelMax+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
		return err
	case n > modelMax:
		return errors.New("the file is larger than the model should be")
	case hex.EncodeToString(h.Sum(nil)) != modelSHA1:
		return errors.New("the file does not match the published checksum")
	}
	return os.Rename(path+".part", path)
}

// progress shows how much of the model has arrived.
type progress struct{ a *ai }

func (p progress) Write(b []byte) (int, error) {
	p.a.got.Add(int64(len(b)))
	p.a.localNote.Store(fmt.Sprintf("Downloading the speech model: %d of %d MB…", p.a.got.Load()>>20, modelMB))
	return len(b), nil
}

// transcribeLocal makes SRT captions with the built-in engine: on the GPU when
// it works there, otherwise on half the processor's cores.
func (a *ai) transcribeLocal(ctx context.Context, wav string, wait time.Duration) (srt []byte, gpu bool, err error) {
	if _, err := os.Stat(a.modelPath()); err != nil {
		return nil, false, errors.New("the speech model is not downloaded yet")
	}
	base := strings.TrimSuffix(wav, filepath.Ext(wav))
	defer os.Remove(base + ".srt")
	run := func(noGPU bool) (string, error) {
		args := []string{"-n", "15", whisperBin, "-m", a.modelPath(), "-f", wav, "-osrt", "-of", base,
			"-l", "en", "-t", strconv.Itoa(max(1, runtime.NumCPU()/2))}
		if noGPU {
			args = append(args, "-ng")
		}
		cctx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		out, err := exec.CommandContext(cctx, "nice", args...).CombinedOutput()
		if len(out) > 4000 {
			out = out[len(out)-4000:]
		}
		return string(out), err
	}
	out, err := run(a.noGPU.Load())
	if err != nil && !a.noGPU.Load() && ctx.Err() == nil {
		log.Printf("Built-in Whisper failed on the GPU; using the processor from now on: %v %s", err, lastLine(out))
		a.noGPU.Store(true)
		out, err = run(true)
	}
	if err != nil {
		return nil, false, fmt.Errorf("built-in Whisper failed: %v %s", err, lastLine(out))
	}
	srt, err = os.ReadFile(base + ".srt")
	return srt, strings.Contains(out, "using Vulkan"), err
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	return s[strings.LastIndex(s, "\n")+1:]
}
