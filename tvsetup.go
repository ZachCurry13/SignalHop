package main

import (
	"bytes"
	"io/fs"
	"net/http"
	"regexp"
)

var releaseRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// serveTVSetup hands out the LG TV setup script with this SignalHop's version filled in, so the
// TV gets the matching app. It is public: a TV's shell cannot sign in, and the script holds
// nothing private. Test builds leave the placeholder, which the script refuses.
func serveTVSetup(w http.ResponseWriter, _ *http.Request) {
	b, err := fs.ReadFile(webFS, "web/tv-setup.sh")
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	if releaseRe.MatchString(version) {
		b = bytes.Replace(b, []byte("'@VERSION@'"), []byte("'"+version+"'"), 1)
	}
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	w.Write(b)
}
