package main

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"os"
	"strings"
	"time"
)

// Routes for the built-in Whisper (whisper_local.go).
func registerLocalWhisper(mux *http.ServeMux, a *ai) {
	// Download the speech model: only when asked, as it is large.
	mux.HandleFunc("POST /api/ai/whisper/model", func(w http.ResponseWriter, _ *http.Request) {
		if !a.st.saves() {
			jsonError(w, http.StatusConflict, "SignalHop has no writable /config folder to keep the model in.")
			return
		}
		go a.fetchModel()
		time.Sleep(100 * time.Millisecond)
		writeJSON(w, http.StatusOK, a.view())
	})

	// A second of silence shows whether the Whisper server (or the built-in one) answers.
	mux.HandleFunc("POST /api/ai/whisper/test", func(w http.ResponseWriter, r *http.Request) {
		if a.st.get().AI.Local {
			a.testLocal(w, r)
			return
		}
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
}

// testLocal runs the built-in Whisper on a second of silence and says where it ran.
func (a *ai) testLocal(w http.ResponseWriter, r *http.Request) {
	tmp, err := os.CreateTemp("", "silence-*.wav")
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer os.Remove(tmp.Name())
	tmp.Write(silentWAV(16000))
	tmp.Close()
	done, err := a.take(r.Context())
	if err != nil {
		jsonError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	defer done()
	began := time.Now()
	_, gpu, err := a.transcribeLocal(r.Context(), tmp.Name(), 2*time.Minute)
	if err != nil {
		jsonError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "seconds": time.Since(began).Seconds(), "gpu": gpu})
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
