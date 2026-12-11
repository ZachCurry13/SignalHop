package main

import "net/http"

// Display choices that follow a household rather than one browser: the TV's text size
// and the caption look, set on a phone or computer and used by the TV page too.
type displayConf struct {
	TVText string `json:"tvText,omitempty"` // "", "large"
	CCSize string `json:"ccSize,omitempty"` // "", "large", "xl"
	CCBack string `json:"ccBack,omitempty"` // "", "clear" (no box behind captions)
	Score  string `json:"score,omitempty"`  // "" (ad breaks and taps), "always", "off": the score bar (score-bar.js)
	// WarmNext: keep the next favorite ready on a free tuner (ready_api.go).
	WarmNext bool `json:"warmNext,omitempty"`
}

var displayValues = map[string][]string{"tvText": {"", "large"}, "ccSize": {"", "large", "xl"}, "ccBack": {"", "clear"}, "score": {"", "always", "off"}}

func registerDisplay(mux *http.ServeMux, st *store) {
	mux.HandleFunc("GET /api/display", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, st.get().Display)
	})
	mux.HandleFunc("POST /api/display", func(w http.ResponseWriter, r *http.Request) {
		var d displayConf
		if !readBody(w, r, &d) {
			return
		}
		for k, v := range map[string]string{"tvText": d.TVText, "ccSize": d.CCSize, "ccBack": d.CCBack, "score": d.Score} {
			if !contains(displayValues[k], v) {
				jsonError(w, http.StatusBadRequest, "unknown "+k)
				return
			}
		}
		if err := st.update(func(s *settings) { s.Display = d }); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, d)
	})
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
