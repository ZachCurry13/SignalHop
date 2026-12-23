package main

import (
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net/http"
	"slices"
	"strings"
)

// streamTag is a public name for a session: it can stop the stream but not
// watch it or keep it alive, so viewers can free each other's tuners.
func streamTag(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}

// label marks each busy tuner as a SignalHop recording, this viewer's ("me"),
// other SignalHop viewers', Plex's (through SignalHop), or another app's
// (HDHomeRun app, a TV, a DVR). SignalHop shares one tuner per channel, so a
// channel's viewers, recordings and Plex streams all sit on one tuner.
func (m *manager) label(rep *tunerReport, me string, recording []string) {
	feeds := m.hub.snapshot()
	m.mu.Lock()
	watching := map[string]string{} // channel -> "me" or "signalhop"
	devices := map[string][]string{}
	for _, s := range m.sessions {
		if !s.file && s.device != "" && !slices.Contains(devices[s.channel], s.device) {
			devices[s.channel] = append(devices[s.channel], s.device)
		}
		if !s.file && watching[s.channel] != "me" {
			watching[s.channel] = map[bool]string{true: "me", false: "signalhop"}[s.id == me]
		}
	}
	m.mu.Unlock()
	for i := range rep.Tuners {
		t := &rep.Tuners[i]
		if !t.busy {
			continue
		}
		t.User = "other"
		f, ok := feeds[t.Channel]
		if !ok {
			continue
		}
		delete(feeds, t.Channel) // one tuner per shared channel
		t.Stream, t.Since, t.Shared = f.tag, f.started.Unix(), f.kinds["viewer"]+f.kinds["plex"]
		slices.Sort(devices[t.Channel]) // the same order at every refresh
		t.Devices = strings.Join(devices[t.Channel], ", ")
		switch {
		case slices.Contains(recording, t.Channel) || f.kinds["recording"] > 0:
			t.User = "recording"
		case watching[t.Channel] != "":
			t.User = watching[t.Channel]
		case f.kinds["plex"] > 0:
			t.User = "plex"
		default:
			t.User = "signalhop"
		}
	}
}

// deviceName names the kind of device from its browser's User-Agent, to show who
// is using a tuner. Only matched against known words, never shown as sent.
func deviceName(ua string) string {
	for _, d := range [][2]string{
		{"Web0S", "LG TV"}, {"webOS", "LG TV"}, {"CrKey", "Chromecast"}, {"iPhone", "iPhone"}, {"iPad", "iPad"},
		{"Android", "Android"}, {"CrOS", "Chromebook"}, {"Macintosh", "Mac"}, {"Windows", "Windows PC"}, {"Linux", "Linux computer"},
	} {
		if strings.Contains(ua, d[0]) {
			return d[1]
		}
	}
	return ""
}

func registerUsage(mux *http.ServeMux, m *manager) {
	mux.HandleFunc("POST /api/tuner/stop", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Stream string }
		if !readBody(w, r, &req) {
			return
		}
		if !m.hub.stopTag(req.Stream) {
			jsonError(w, http.StatusNotFound, "that stream has already stopped")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// registerFree lets the page free a tuner that another device (a TV, another app) holds.
// Tuners SignalHop uses are stopped with /api/tuner/stop instead, recordings from Recordings.
func registerFree(mux *http.ServeMux, m *manager, d *dvr) {
	mux.HandleFunc("POST /api/tuner/free", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Tuner string }
		if !readBody(w, r, &req) {
			return
		}
		rep, err := m.dev.status()
		if err != nil {
			jsonError(w, http.StatusBadGateway, err.Error())
			return
		}
		var recording []string
		if d != nil {
			recording = d.channelsRecording()
		}
		m.label(&rep, "", recording)
		i := slices.IndexFunc(rep.Tuners, func(t tunerStatus) bool { return t.Resource == req.Tuner })
		if i < 0 || rep.Tuners[i].User != "other" {
			jsonError(w, http.StatusConflict, "that tuner is not in use by another device any more")
			return
		}
		if err := m.dev.freeTuner(req.Tuner); err != nil {
			jsonError(w, http.StatusBadGateway, "the tuner refused: "+err.Error())
			return
		}
		log.Printf("freed %s (was showing %s on another device)", req.Tuner, rep.Tuners[i].Channel)
		w.WriteHeader(http.StatusNoContent)
	})
}
