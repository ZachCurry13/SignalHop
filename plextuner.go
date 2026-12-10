package main

// SignalHop as a network tuner for Plex, Jellyfin or Emby (opt-in, TUNER_PORT).
// It answers like an HDHomeRun, so a media server adds it by address; its streams
// then share SignalHop's tuners: a channel already being watched costs no extra tuner.
// These routes have no sign-in (media servers cannot sign in), so they are only
// served on their own port, and only when TUNER_PORT is set.

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"time"
)

const plexDeviceID = "5348B0B0" // fixed, so a media server keeps recognizing this tuner

func plexTunerMux(dev *device, h *hub) *http.ServeMux {
	mux := http.NewServeMux()
	base := func(r *http.Request) string {
		if validHost(r.Host) == nil {
			return "http://" + r.Host
		}
		return ""
	}
	mux.HandleFunc("GET /discover.json", func(w http.ResponseWriter, r *http.Request) {
		count := 2
		if t := dev.current(); t != nil && t.Tuners > 0 {
			count = t.Tuners
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"FriendlyName": "SignalHop", "Manufacturer": "SignalHop", "ModelNumber": "HDHR5-2US",
			"FirmwareName": "hdhomerun5_atsc", "FirmwareVersion": "20200101", "DeviceID": plexDeviceID,
			"DeviceAuth": "", "TunerCount": count, "BaseURL": base(r), "LineupURL": base(r) + "/lineup.json",
		})
	})
	mux.HandleFunc("GET /lineup_status.json", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ScanInProgress": 0, "ScanPossible": 0, "Source": "Antenna", "SourceList": []string{"Antenna"}})
	})
	mux.HandleFunc("GET /lineup.json", func(w http.ResponseWriter, r *http.Request) {
		list, err := dev.channels(false)
		if err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		out := make([]map[string]string, 0, len(list))
		for _, c := range list {
			out = append(out, map[string]string{"GuideNumber": c.GuideNumber, "GuideName": c.GuideName, "URL": base(r) + "/auto/v" + c.GuideNumber})
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("GET /auto/{ch}", func(w http.ResponseWriter, r *http.Request) {
		ch := r.PathValue("ch")
		if len(ch) < 2 || ch[0] != 'v' {
			http.NotFound(w, r)
			return
		}
		serveTS(w, r, dev, h, ch[1:])
	})
	return mux
}

// serveTS sends a channel as broadcast (MPEG-TS) to Plex or another app, sharing tuners.
func serveTS(w http.ResponseWriter, r *http.Request, dev *device, h *hub, ch string) {
	if !channelRe.MatchString(ch) || !dev.hasChannel(ch) {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	t, err := h.open(ctx, ch, "plex")
	cancel()
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, errTunersBusy) {
			code = http.StatusServiceUnavailable // what a real tuner answers; media servers show "no tuner available"
		}
		http.Error(w, err.Error(), code)
		return
	}
	defer t.Close()
	stop := context.AfterFunc(r.Context(), func() { t.Close() })
	defer stop()
	w.Header().Set("Content-Type", "video/mp2t")
	io.Copy(flushWriter{w}, t)
}

// flushWriter sends each chunk at once, as a live stream must.
type flushWriter struct{ w http.ResponseWriter }

func (f flushWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if fl, ok := f.w.(http.Flusher); ok {
		fl.Flush()
	}
	return n, err
}

// servePlexTuner runs the tuner routes on their own port until ctx ends.
func servePlexTuner(ctx context.Context, port string, dev *device, h *hub) {
	srv := &http.Server{Addr: ":" + port, Handler: plexTunerMux(dev, h), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		srv.Close()
	}()
	log.Printf("Network tuner for Plex/Jellyfin/Emby on :%s (no sign-in on this port; keep it on the home network)", port)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Printf("network tuner: %v", err)
	}
}
