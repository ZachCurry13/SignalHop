package main

import (
	"fmt"
	"net/http"
	"net/url"
)

// Channel scan on the HDHomeRun, from the page. A scan takes every tuner for a few
// minutes, so viewers stop and it never starts while something records.

type scanStatus struct {
	ScanInProgress int      `json:"scanning"`
	Progress       int      `json:"progress"`
	Found          int      `json:"found"`
	Source         string   `json:"source"`
	SourceList     []string `json:"sources"`
}

func registerScan(mux *http.ServeMux, dev *device, m *manager, d *dvr) {
	mux.HandleFunc("GET /api/tuner/scan", func(w http.ResponseWriter, _ *http.Request) {
		var st scanStatus
		if err := dev.getJSON("/lineup_status.json", &st); err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("POST /api/tuner/scan", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Source string }
		if !readBody(w, r, &req) {
			return
		}
		if req.Source != "Antenna" && req.Source != "Cable" && req.Source != "abort" {
			jsonError(w, http.StatusBadRequest, "source must be Antenna or Cable")
			return
		}
		if d != nil && len(d.channelsRecording()) > 0 && req.Source != "abort" {
			jsonError(w, http.StatusConflict, "something is recording; scan once it ends")
			return
		}
		t := dev.current()
		if t == nil {
			jsonError(w, http.StatusBadGateway, errNoTuner.Error())
			return
		}
		q := "scan=abort"
		if req.Source != "abort" {
			m.stopAll() // the scan takes every tuner anyway
			q = "scan=start&source=" + url.QueryEscape(req.Source)
		}
		resp, err := dev.client.Post("http://"+t.Host+"/lineup.post?"+q, "text/plain", nil)
		if err != nil {
			jsonError(w, http.StatusBadGateway, fmt.Sprintf("tuner unreachable: %v", err))
			return
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			jsonError(w, http.StatusBadGateway, "the tuner refused: "+resp.Status)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
}
