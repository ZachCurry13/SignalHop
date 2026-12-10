package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

type aiView struct {
	aiConf
	Picking bool   `json:"picking"`
	Note    string `json:"note"`
}

func (a *ai) view() aiView {
	return aiView{aiConf: a.st.get().AI, Picking: a.picking.Load(), Note: a.pickNote.Load().(string)}
}

func registerAI(mux *http.ServeMux, a *ai, d *dvr) {
	mux.HandleFunc("GET /api/ai", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, a.view()) })

	// Switches and addresses. Turning the smart guide on finds Ollama and picks a model when needed.
	mux.HandleFunc("POST /api/ai", func(w http.ResponseWriter, r *http.Request) {
		var req aiConf
		if !readBody(w, r, &req) {
			return
		}
		for _, addr := range []*string{&req.Ollama, &req.Whisper} {
			if *addr == "" {
				continue
			}
			ok, err := checkAddress(*addr)
			if err != nil {
				jsonError(w, http.StatusBadRequest, err.Error())
				return
			}
			*addr = ok
		}
		if req.Guide && req.Ollama == "" {
			ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
			req.Ollama = a.findOllama(ctx)
			cancel()
			if req.Ollama == "" {
				jsonError(w, http.StatusBadRequest, "No Ollama found on this machine. Enter its address.")
				return
			}
		}
		if req.Captions && req.Whisper == "" {
			jsonError(w, http.StatusBadRequest, "Enter the Whisper server's address first.")
			return
		}
		old := a.st.get().AI
		if req.Ollama != old.Ollama {
			req.Model = "" // a different server: test its models
		} else {
			req.Model = old.Model
		}
		if err := a.st.update(func(s *settings) { s.AI = req }); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if req.Guide && req.Model == "" {
			go a.pickModel()
		}
		writeJSON(w, http.StatusOK, a.view())
	})
	mux.HandleFunc("POST /api/ai/pick", func(w http.ResponseWriter, _ *http.Request) {
		if a.st.get().AI.Ollama == "" {
			jsonError(w, http.StatusBadRequest, "No Ollama address set")
			return
		}
		go a.pickModel()
		time.Sleep(100 * time.Millisecond)
		writeJSON(w, http.StatusOK, a.view())
	})

	ready := func(w http.ResponseWriter) bool {
		c := a.st.get().AI
		if !c.Guide || c.Model == "" {
			jsonError(w, http.StatusConflict, "The smart guide is off")
			return false
		}
		return true
	}
	mux.HandleFunc("GET /api/ai/ask", func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if n := utf8.RuneCountInString(q); n < 3 || n > 200 {
			jsonError(w, http.StatusBadRequest, "ask in 3 to 200 letters")
			return
		}
		if !ready(w) {
			return
		}
		f, found, err := a.ask(r.Context(), q)
		if err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"filters": f, "found": found})
	})
	mux.HandleFunc("GET /api/ai/tonight", func(w http.ResponseWriter, r *http.Request) {
		var chs []string
		for _, c := range strings.Split(r.URL.Query().Get("ch"), ",") {
			if channelRe.MatchString(c) && len(chs) < 30 {
				chs = append(chs, c)
			}
		}
		if !ready(w) {
			return
		}
		picks, err := a.tonight(r.Context(), chs)
		if err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"picks": picks})
	})

	// A second of silence shows whether the Whisper server answers.
	mux.HandleFunc("POST /api/ai/whisper/test", func(w http.ResponseWriter, r *http.Request) {
		addr := a.st.get().AI.Whisper
		if addr == "" {
			jsonError(w, http.StatusBadRequest, "No Whisper address set")
			return
		}
		tmp, err := os.CreateTemp("", "silence-*.wav")
		if err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer os.Remove(tmp.Name())
		tmp.Write(silentWAV(16000))
		tmp.Close()
		began := time.Now()
		_, err = a.upload(r.Context(), addr+"/inference", tmp.Name(), 30*time.Second)
		if err != nil && strings.Contains(err.Error(), "404") {
			_, err = a.upload(r.Context(), addr+"/v1/audio/transcriptions", tmp.Name(), 30*time.Second)
		}
		if err != nil {
			jsonError(w, http.StatusBadGateway, "Whisper server: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "seconds": time.Since(began).Seconds()})
	})

	if d == nil {
		return
	}
	d.ai = a
	// Make AI captions for one saved recording now (it must have none).
	mux.HandleFunc("POST /api/dvr/jobs/{id}/captions", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !jobIDRe.MatchString(id) || !a.st.get().AI.Captions {
			jsonError(w, http.StatusBadRequest, "AI captions are off")
			return
		}
		d.queueCaptions(id)
		writeJSON(w, http.StatusOK, d.view())
	})
	// The captions of a recording, as cues the page and the TV draw over the picture.
	mux.HandleFunc("GET /api/dvr/jobs/{id}/cues", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var j job
		d.store.read(func(db *dvrDB) {
			if x := db.job(id); x != nil {
				j = *x
			}
		})
		if !jobIDRe.MatchString(id) || j.File == "" {
			http.NotFound(w, r)
			return
		}
		b, err := readSmall(d.srtPath(j), 5<<20)
		if err != nil {
			writeJSON(w, http.StatusOK, []cue{})
			return
		}
		writeJSON(w, http.StatusOK, parseSRT(string(b)))
	})
}

func readSmall(path string, limit int64) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if fi.Size() > limit {
		return nil, errors.New("too big")
	}
	return os.ReadFile(path)
}

// silentWAV is n samples of 16 kHz mono silence with a WAV header.
func silentWAV(n int) []byte {
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	le(uint32(36 + n*2))
	b.WriteString("WAVEfmt ")
	le(uint32(16))
	le(uint16(1))
	le(uint16(1))
	le(uint32(16000))
	le(uint32(32000))
	le(uint16(2))
	le(uint16(16))
	b.WriteString("data")
	le(uint32(n * 2))
	b.Write(make([]byte, n*2))
	return b.Bytes()
}
