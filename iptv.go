package main

// Links for other apps (VLC, Kodi, TiviMate, Jellyfin Live TV): a channel list
// (M3U) and a guide (XMLTV). These apps cannot sign in, so the links carry a
// secret key instead; they are off until switched on, and "make new links"
// replaces the key.

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func registerIPTV(mux *http.ServeMux, st *store, dev *device, g *guide, h *hub) {
	base := func(r *http.Request) string {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		if validHost(r.Host) != nil {
			return ""
		}
		return scheme + "://" + r.Host
	}
	view := func(w http.ResponseWriter, r *http.Request) {
		key := st.get().IPTVKey
		if key == "" {
			writeJSON(w, http.StatusOK, map[string]any{"on": false})
			return
		}
		p := base(r) + "/iptv/" + key
		writeJSON(w, http.StatusOK, map[string]any{"on": true, "playlist": p + "/channels.m3u", "guide": p + "/guide.xml"})
	}
	mux.HandleFunc("GET /api/iptv", view)
	mux.HandleFunc("POST /api/iptv", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ On, Renew bool }
		if !readBody(w, r, &req) {
			return
		}
		err := st.update(func(s *settings) {
			switch {
			case !req.On:
				s.IPTVKey = ""
			case req.Renew || s.IPTVKey == "":
				s.IPTVKey = newID()
			}
		})
		if err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error()+": the links would stop working at the next restart")
			return
		}
		view(w, r)
	})

	// keyOK checks the link's key; a wrong or switched-off key looks like a missing page.
	keyOK := func(w http.ResponseWriter, r *http.Request) bool {
		key := st.get().IPTVKey
		if key == "" || !same(r.PathValue("key"), key) {
			http.NotFound(w, r)
			return false
		}
		return true
	}
	mux.HandleFunc("GET /iptv/{key}/channels.m3u", func(w http.ResponseWriter, r *http.Request) {
		if !keyOK(w, r) {
			return
		}
		list, err := dev.channels(false)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		p := base(r) + "/iptv/" + r.PathValue("key")
		w.Header().Set("Content-Type", "audio/x-mpegurl; charset=utf-8")
		fmt.Fprintf(w, "#EXTM3U url-tvg=%q\n", p+"/guide.xml")
		for _, c := range list {
			if !channelRe.MatchString(c.GuideNumber) {
				continue
			}
			name := m3uText(c.GuideName)
			fmt.Fprintf(w, "#EXTINF:-1 tvg-id=\"%s\" tvg-chno=\"%s\" tvg-name=\"%s\",%s %s\n%s/watch/%s\n",
				c.GuideNumber, c.GuideNumber, name, c.GuideNumber, name, p, c.GuideNumber)
		}
	})
	mux.HandleFunc("GET /iptv/{key}/guide.xml", func(w http.ResponseWriter, r *http.Request) {
		if !keyOK(w, r) {
			return
		}
		list, _ := dev.channels(false)
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.Write([]byte(xml.Header))
		xml.NewEncoder(w).Encode(xmltv(list, g.upcoming()))
	})
	mux.HandleFunc("GET /iptv/{key}/watch/{ch}", func(w http.ResponseWriter, r *http.Request) {
		if keyOK(w, r) {
			serveTS(w, r, dev, h, r.PathValue("ch"))
		}
	})
}

// m3uText keeps a tuner-supplied name from breaking the playlist's line or quotes.
func m3uText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '"' || r == ',' || r < ' ' {
			return ' '
		}
		return r
	}, s)
}

type xmltvDoc struct {
	XMLName  xml.Name       `xml:"tv"`
	Source   string         `xml:"generator-info-name,attr"`
	Channels []xmltvChannel `xml:"channel"`
	Programs []xmltvProgram `xml:"programme"`
}

type xmltvChannel struct {
	ID   string   `xml:"id,attr"`
	Name []string `xml:"display-name"`
}

type xmltvProgram struct {
	Start   string    `xml:"start,attr"`
	Stop    string    `xml:"stop,attr"`
	Channel string    `xml:"channel,attr"`
	Title   string    `xml:"title"`
	Sub     string    `xml:"sub-title,omitempty"`
	Desc    string    `xml:"desc,omitempty"`
	Episode *xmltvEp  `xml:"episode-num,omitempty"`
	New     *struct{} `xml:"new,omitempty"`
}

type xmltvEp struct {
	System string `xml:"system,attr"`
	Value  string `xml:",chardata"`
}

func xmltv(list []Channel, guide map[string][]program) xmltvDoc {
	doc := xmltvDoc{Source: "SignalHop"}
	stamp := func(t int64) string { return time.Unix(t, 0).UTC().Format("20060102150405 -0700") }
	for _, c := range list {
		doc.Channels = append(doc.Channels, xmltvChannel{ID: c.GuideNumber, Name: []string{c.GuideNumber + " " + c.GuideName, c.GuideName, c.GuideNumber}})
		for _, p := range guide[c.GuideNumber] {
			x := xmltvProgram{Start: stamp(p.Start), Stop: stamp(p.End), Channel: c.GuideNumber, Title: p.Title, Sub: p.EpisodeTitle, Desc: p.Synopsis}
			if p.EpisodeNumber != "" {
				x.Episode = &xmltvEp{System: "onscreen", Value: p.EpisodeNumber}
			}
			if p.First {
				x.New = &struct{}{}
			}
			doc.Programs = append(doc.Programs, x)
		}
	}
	return doc
}
