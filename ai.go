package main

// AI on the home network, all optional and off until switched on: a language model
// (Ollama) for the smart guide (ai_guide.go) and a speech-to-text server (Whisper) for
// captions (captions.go). Nothing is sent anywhere else, and no model is downloaded.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// aiConf is kept in settings.json.
type aiConf struct {
	Guide    bool   `json:"guide,omitempty"`    // smart guide on
	Ollama   string `json:"ollama,omitempty"`   // address, such as http://nas:11434
	Model    string `json:"model,omitempty"`    // picked by test (ai_pick.go)
	Captions bool   `json:"captions,omitempty"` // captions for new recordings
	Whisper  string `json:"whisper,omitempty"`  // speech-to-text server address
	Local    bool   `json:"local,omitempty"`    // use the built-in Whisper (whisper_local.go) instead of a server
}

type ai struct {
	st        *store
	g         *guide
	client    *http.Client
	downUntil atomic.Int64
	turn      chan struct{} // one AI job at a time: the models share one GPU
	picking   atomic.Bool
	pickNote  atomic.Value // string: the last model test's result
	tonightC  tonightCache

	fetching  atomic.Bool  // the speech model is downloading
	got       atomic.Int64 // bytes of it so far
	localNote atomic.Value // string: the built-in Whisper's last news
	noGPU     atomic.Bool  // the built-in Whisper failed on the GPU: use the processor
}

func newAI(st *store, g *guide) *ai {
	a := &ai{st: st, g: g, client: &http.Client{}, turn: make(chan struct{}, 1)}
	a.pickNote.Store("")
	a.localNote.Store("")
	return a
}

// do sends one request with a time limit and reads at most limit bytes. After a timeout
// the AI server is treated as down for two minutes, so a dead server never piles up waits.
func (a *ai) do(ctx context.Context, wait time.Duration, method, addr, ctype string, body io.Reader, limit int64) ([]byte, error) {
	if time.Now().Unix() < a.downUntil.Load() {
		return nil, errors.New("the AI server did not answer a moment ago; trying again in a few minutes")
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, addr, body)
	if err != nil {
		return nil, err
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	res, err := a.client.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			a.downUntil.Store(time.Now().Add(2 * time.Minute).Unix())
			return nil, fmt.Errorf("no answer within %v", wait)
		}
		return nil, errors.New("could not connect")
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, limit))
	if res.StatusCode >= 300 {
		return b, fmt.Errorf("the AI server answered %d", res.StatusCode)
	}
	return b, nil
}

// take waits for this job's turn on the GPU, or gives up when ctx ends.
func (a *ai) take(ctx context.Context) (func(), error) {
	select {
	case a.turn <- struct{}{}:
		return func() { <-a.turn }, nil
	case <-ctx.Done():
		return nil, errors.New("the AI is busy with another job")
	}
}

// generate asks the model for a JSON answer; temperature 0 keeps answers steady.
func (a *ai) generate(ctx context.Context, model, prompt string) (string, error) {
	c := a.st.get().AI
	if c.Ollama == "" || model == "" {
		return "", errors.New("no language model set up")
	}
	done, err := a.take(ctx)
	if err != nil {
		return "", err
	}
	defer done()
	body, _ := json.Marshal(map[string]any{"model": model, "prompt": prompt, "format": "json", "stream": false,
		"options": map[string]any{"temperature": 0, "num_predict": 400}})
	// 90 s: the first question after a while also loads the model into the GPU.
	b, err := a.do(ctx, 90*time.Second, "POST", c.Ollama+"/api/generate", "application/json", bytes.NewReader(body), 1<<20)
	if err != nil {
		return "", err
	}
	var v struct{ Response string }
	if json.Unmarshal(b, &v) != nil {
		return "", errors.New("that does not look like Ollama")
	}
	return v.Response, nil
}

type model struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// models lists what the Ollama server already has; nothing is downloaded.
func (a *ai) models(ctx context.Context, addr string) ([]model, error) {
	b, err := a.do(ctx, 5*time.Second, "GET", addr+"/api/tags", "", nil, 1<<20)
	if err != nil {
		return nil, err
	}
	var v struct{ Models []model }
	if json.Unmarshal(b, &v) != nil {
		return nil, errors.New("that does not look like Ollama")
	}
	return v.Models, nil
}

// findOllama tries the usual places: this machine, the host that runs this container
// (its default gateway), and a Compose service named "ollama"; on Ollama's own port and
// on the port TrueNAS's Ollama app uses by default.
func (a *ai) findOllama(ctx context.Context) string {
	hosts := []string{"localhost", "ollama"}
	if gw := gateway(); gw != "" {
		hosts = append([]string{gw}, hosts...)
	}
	found := make(chan string, 8)
	n := 0
	for _, h := range hosts {
		for _, p := range []string{"11434", "30068"} {
			n++
			go func(addr string) {
				if isOllama(ctx, addr) {
					found <- addr
					return
				}
				found <- ""
			}("http://" + h + ":" + p)
		}
	}
	for ; n > 0; n-- {
		if addr := <-found; addr != "" {
			return addr
		}
	}
	return ""
}

// gateway reads the default route's gateway: inside a container, the host machine.
func gateway() string {
	b, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n")[1:] {
		f := strings.Fields(line)
		if len(f) > 2 && f[1] == "00000000" && len(f[2]) == 8 {
			v, err := strconv.ParseUint(f[2], 16, 32)
			if err != nil || v == 0 {
				return ""
			}
			return fmt.Sprintf("%d.%d.%d.%d", v&0xff, v>>8&0xff, v>>16&0xff, v>>24)
		}
	}
	return ""
}

// isOllama is a quick probe that, unlike do, never marks the AI as down: most places tried are empty.
func isOllama(ctx context.Context, addr string) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", addr+"/", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 200))
	return strings.Contains(string(b), "Ollama is running")
}
