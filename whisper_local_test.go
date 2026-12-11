package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func localAI(t *testing.T) *ai {
	st := openStore(ramDir(t))
	return newAI(st, nil)
}

func TestModelDownload(t *testing.T) {
	body := []byte("pretend model")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(body) }))
	defer srv.Close()
	oldURL, oldSum, oldMax := modelURL, modelSHA1, modelMax
	defer func() { modelURL, modelSHA1, modelMax = oldURL, oldSum, oldMax }()
	modelURL = srv.URL

	a := localAI(t)
	modelSHA1 = "0000000000000000000000000000000000000000"
	if err := a.download(context.Background()); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("a wrong file was kept: %v", err)
	}
	if _, err := os.Stat(a.modelPath()); err == nil {
		t.Fatal("a file failing its checksum was saved")
	}
	modelMax = 4
	if err := a.download(context.Background()); err == nil {
		t.Fatal("a file over the size limit was kept")
	}
	modelMax = oldMax
	sum := sha1.Sum(body)
	modelSHA1 = hex.EncodeToString(sum[:])
	if err := a.download(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(a.modelPath()); string(got) != string(body) {
		t.Fatalf("saved %q", got)
	}
}

// fakeWhisper puts a stand-in whisper-cli first on PATH. It fails unless given -ng
// when failGPU is set, and writes an SRT file the way whisper-cli does.
func fakeWhisper(t *testing.T, failGPU bool) {
	dir := ramDir(t)
	gpu := `echo "whisper_backend_init_gpu: using Vulkan0 backend"`
	if failGPU {
		gpu = `case " $* " in *" -ng "*) ;; *) echo "vk error" >&2; exit 3 ;; esac`
	}
	script := "#!/bin/sh\n" + gpu + `
while [ $# -gt 0 ]; do [ "$1" = -of ] && out=$2; shift; done
printf '1\n00:00:00,000 --> 00:00:02,000\nHello there.\n' > "$out.srt"
`
	if err := os.WriteFile(filepath.Join(dir, whisperBin), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestTranscribeLocal(t *testing.T) {
	a := localAI(t)
	wav := filepath.Join(ramDir(t), "s.wav")
	os.WriteFile(wav, silentWAV(1600), 0o600)
	if _, _, err := a.transcribeLocal(context.Background(), wav, time.Minute); err == nil {
		t.Fatal("ran without a model")
	}
	os.MkdirAll(filepath.Dir(a.modelPath()), 0o700)
	os.WriteFile(a.modelPath(), []byte("m"), 0o600)

	fakeWhisper(t, false)
	srt, gpu, err := a.transcribeLocal(context.Background(), wav, time.Minute)
	if err != nil || !gpu || !strings.Contains(string(srt), "Hello there.") {
		t.Fatalf("gpu run: %v %v %q", err, gpu, srt)
	}
	fakeWhisper(t, true)
	srt, gpu, err = a.transcribeLocal(context.Background(), wav, time.Minute)
	if err != nil || gpu || !a.noGPU.Load() || !strings.Contains(string(srt), "-->") {
		t.Fatalf("processor fallback: %v %v %q", err, gpu, srt)
	}
	if _, err := os.Stat(strings.TrimSuffix(wav, ".wav") + ".srt"); err == nil {
		t.Error("left the SRT file behind")
	}
}
