package main

import (
	"net/http"
	"strings"
)

// Pictures from the guide: channel logos and show pictures, shown by the page and the TV.

func (g *guide) registerLogos(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/guide/logos", func(w http.ResponseWriter, _ *http.Request) {
		g.get() // fills the logos on first use
		g.logoMu.Lock()
		defer g.logoMu.Unlock()
		writeJSON(w, http.StatusOK, g.logos)
	})
}

// guideImage keeps a picture address only when it is on SiliconDust's image server and
// plain, since pages put it straight into an <img>.
func guideImage(u string) string {
	if len(u) > 300 || !strings.HasPrefix(u, "https://img.hdhomerun.com/") || strings.ContainsAny(u, "\"'<> \\\t\n") {
		return ""
	}
	return u
}
