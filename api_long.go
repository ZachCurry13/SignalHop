package main

import (
	"compress/gzip"
	"encoding/json"
	"net/http"
	"strings"
)

// writeLong is writeJSON for long lists (the two-day guide, all recordings), compressed to a
// quarter or less: a phone away from home loads them over its own connection.
func writeLong(w http.ResponseWriter, r *http.Request, v any) {
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		writeJSON(w, http.StatusOK, v)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Encoding", "gzip")
	z := gzip.NewWriter(w)
	defer z.Close()
	json.NewEncoder(z).Encode(v)
}
