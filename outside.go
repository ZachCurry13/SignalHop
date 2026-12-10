package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// libraryConf names the media server to tell about new recordings.
type libraryConf struct {
	Kind string `json:"kind,omitempty"` // plex, jellyfin, emby; empty is off
	URL  string `json:"url,omitempty"`
	Key  string `json:"key,omitempty"` // Plex token or Jellyfin/Emby API key
}

// alertConf is where alerts go and which ones to send.
type alertConf struct {
	URL      string `json:"url,omitempty"` // an ntfy topic or any address that takes a POST
	Failed   bool   `json:"failed,omitempty"`
	Missed   bool   `json:"missed,omitempty"`
	LowSpace bool   `json:"lowSpace,omitempty"`
	Saved    bool   `json:"saved,omitempty"`
}

type alertKind int

const (
	alertFailed alertKind = iota
	alertMissed
	alertLowSpace
	alertSaved
)

// outside makes the calls to the media server and the alert address.
type outside struct {
	st        *store
	client    *http.Client
	downUntil atomic.Int64 // after a timeout, skip outside calls until then
}

func newOutside(st *store) *outside {
	return &outside{st: st, client: &http.Client{Timeout: 10 * time.Second}}
}

// checkAddress accepts an http(s) address typed in the page.
func checkAddress(s string) (string, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	u, err := url.Parse(s)
	if s == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(s) > 300 || strings.ContainsAny(s, " \t\r\n") {
		return "", errors.New("enter a full address starting with http:// or https://")
	}
	return s, nil
}

// checkKey accepts a token: printable, no spaces, so it is safe in a header.
func checkKey(s string) error {
	if len(s) > 200 {
		return errors.New("that key is too long")
	}
	for _, r := range s {
		if r <= ' ' || r > '~' {
			return errors.New("a key has no spaces or special characters")
		}
	}
	return nil
}

// call sends one request with the limits every outside call has; it reads at most 1 MB.
func (o *outside) call(ctx context.Context, method, addr string, body io.Reader, hdr map[string]string) ([]byte, error) {
	if time.Now().Unix() < o.downUntil.Load() {
		return nil, errors.New("skipped: the last outside call timed out, so the network is treated as down for a few minutes")
	}
	req, err := http.NewRequestWithContext(ctx, method, addr, body)
	if err != nil {
		return nil, err
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := o.client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "Timeout") {
			o.downUntil.Store(time.Now().Add(5 * time.Minute).Unix())
			return nil, errors.New("no answer within 10 seconds")
		}
		return nil, errors.New("could not connect")
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return nil, errors.New("the key was refused")
	}
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("the server answered %d", res.StatusCode)
	}
	return b, nil
}

// refreshLibrary asks the media server to look for new files; it returns how many libraries it has.
func (o *outside) refreshLibrary(ctx context.Context, scan bool) (int, error) {
	c := o.st.get().Library
	if c.Kind == "" || c.URL == "" {
		return 0, errors.New("no media server set")
	}
	if c.Kind == "plex" {
		h := map[string]string{"X-Plex-Token": c.Key, "Accept": "application/json"}
		b, err := o.call(ctx, "GET", c.URL+"/library/sections", nil, h)
		if err != nil {
			return 0, err
		}
		var v struct {
			MediaContainer struct{ Directory []struct{ Key string } }
		}
		if json.Unmarshal(b, &v) != nil {
			return 0, errors.New("that does not look like a Plex server")
		}
		for _, dir := range v.MediaContainer.Directory {
			if scan && validKey(dir.Key) {
				if _, err := o.call(ctx, "GET", c.URL+"/library/sections/"+dir.Key+"/refresh", nil, h); err != nil {
					return 0, err
				}
			}
		}
		return len(v.MediaContainer.Directory), nil
	}
	h := map[string]string{"X-Emby-Token": c.Key} // Jellyfin and Emby share this API
	b, err := o.call(ctx, "GET", c.URL+"/Library/VirtualFolders", nil, h)
	if err != nil {
		return 0, err
	}
	var libs []json.RawMessage
	if json.Unmarshal(b, &libs) != nil {
		return 0, errors.New("that does not look like a Jellyfin or Emby server")
	}
	if scan {
		if _, err := o.call(ctx, "POST", c.URL+"/Library/Refresh", nil, h); err != nil {
			return 0, err
		}
	}
	return len(libs), nil
}

func validKey(s string) bool {
	return s != "" && len(s) < 20 && strings.Trim(s, "0123456789") == ""
}

// send posts one alert, if that kind is switched on; test sends regardless.
func (o *outside) send(ctx context.Context, kind alertKind, title, text string, test bool) error {
	c := o.st.get().Alerts
	on := map[alertKind]bool{alertFailed: c.Failed, alertMissed: c.Missed, alertLowSpace: c.LowSpace, alertSaved: c.Saved}[kind]
	if c.URL == "" || (!on && !test) {
		return nil
	}
	_, err := o.call(ctx, "POST", c.URL, strings.NewReader(text), map[string]string{"Title": "SignalHop: " + title, "Content-Type": "text/plain; charset=utf-8"})
	return err
}

// alert sends in the background so a slow server never holds up recording.
func (d *dvr) alert(kind alertKind, title, text string) {
	if d.out == nil {
		return
	}
	go func() {
		if err := d.out.send(context.Background(), kind, title, text, false); err != nil {
			log.Printf("alert %q not sent: %v", title, err)
		}
	}()
}

// refreshLibrary tells the media server about a new recording, in the background.
func (d *dvr) refreshLibrary() {
	if d.out == nil || d.out.st.get().Library.Kind == "" {
		return
	}
	go func() {
		if _, err := d.out.refreshLibrary(context.Background(), true); err != nil {
			log.Printf("media server refresh failed: %v", err)
		}
	}()
}
