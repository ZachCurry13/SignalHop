package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"regexp"
)

// The main page is put together once at start-up from index.html and its parts
// (web/parts), which keeps each file short. A missing part stops start-up, so a
// broken build never serves half a page.
var includeRe = regexp.MustCompile(`<!--include (parts/[a-z-]+\.html)-->`)

func buildPage(web fs.FS) ([]byte, error) {
	page, err := fs.ReadFile(web, "index.html")
	if err != nil {
		return nil, err
	}
	var missing error
	page = includeRe.ReplaceAllFunc(page, func(m []byte) []byte {
		part, err := fs.ReadFile(web, string(includeRe.FindSubmatch(m)[1]))
		if err != nil {
			missing = fmt.Errorf("page part: %w", err)
		}
		return bytes.TrimRight(part, "\n")
	})
	return page, missing
}

func registerPage(mux *http.ServeMux, web fs.FS) error {
	page, err := buildPage(web)
	if err != nil {
		return err
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(page)
	})
	return nil
}
