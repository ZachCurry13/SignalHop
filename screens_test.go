package main

import (
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestIPTVLinks(t *testing.T) {
	dev := fakeTuner(t, `[{"GuideNumber":"5.1","GuideName":"Five \"Main\",\nHD"},{"GuideNumber":"7.1","GuideName":"Seven"}]`)
	st := openStore(ramDir(t))
	mux := http.NewServeMux()
	g := &guide{dev: dev}
	registerIPTV(mux, st, dev, g, newHub(dev))
	do := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "nas.local:8080"
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		return rec
	}
	if do("GET", "/iptv/x/channels.m3u", "").Code != 404 {
		t.Error("links must not work while switched off")
	}
	do("POST", "/api/iptv", `{"on":true}`)
	key := st.get().IPTVKey
	if len(key) != 32 {
		t.Fatalf("key = %q", key)
	}
	if do("GET", "/iptv/"+strings.Repeat("0", 32)+"/channels.m3u", "").Code != 404 {
		t.Error("a wrong key must not work")
	}
	m3u := do("GET", "/iptv/"+key+"/channels.m3u", "").Body.String()
	for _, want := range []string{"#EXTM3U url-tvg=\"http://nas.local:8080/iptv/" + key + "/guide.xml\"", "tvg-name=\"Five  Main   HD\"", "http://nas.local:8080/iptv/" + key + "/watch/7.1"} {
		if !strings.Contains(m3u, want) {
			t.Errorf("playlist lacks %q:\n%s", want, m3u)
		}
	}
	if n := strings.Count(m3u, "\n"); n != 5 {
		t.Errorf("playlist has %d lines, want 5 (a name must not add lines):\n%s", n, m3u)
	}
	var doc xmltvDoc
	if err := xml.Unmarshal(do("GET", "/iptv/"+key+"/guide.xml", "").Body.Bytes(), &doc); err != nil || len(doc.Channels) != 2 {
		t.Errorf("guide: %v, %d channels", err, len(doc.Channels))
	}
	do("POST", "/api/iptv", `{"on":true,"renew":true}`)
	if st.get().IPTVKey == key || do("GET", "/iptv/"+key+"/channels.m3u", "").Code != 404 {
		t.Error("new links must replace the old key")
	}
	do("POST", "/api/iptv", `{"on":false}`)
	if st.get().IPTVKey != "" {
		t.Error("switching off must forget the key")
	}
}

func TestXMLTVProgram(t *testing.T) {
	doc := xmltv([]Channel{{GuideNumber: "5.1", GuideName: "Five"}}, map[string][]program{
		"5.1": {{show: show{Title: "News & <More>", EpisodeNumber: "S01E02", First: true}, Start: 0, End: 1800}},
	})
	b, _ := xml.Marshal(doc)
	for _, want := range []string{`start="19700101000000 +0000"`, `stop="19700101003000 +0000"`, "News &amp; &lt;More&gt;", `<episode-num system="onscreen">S01E02</episode-num>`, "<new></new>"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("guide lacks %s:\n%s", want, b)
		}
	}
}

func TestCastLinks(t *testing.T) {
	root := ramDir(t)
	m := newManager(root, &device{}, 0)
	m.command = fakeFFmpeg
	mux := http.NewServeMux()
	registerCast(mux, m)
	do := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec
	}
	if do("POST", "/api/cast", `{"session":"0123456789abcdef0123456789abcdef"}`).Code != 400 {
		t.Error("a cast link needs a real session")
	}
	if do("GET", "/cast/nope/live.m3u8", "").Code != 404 {
		t.Error("an unknown cast link must not work")
	}
	c := &castLinks{links: map[string]castLink{}}
	tok := c.add("abc")
	if c.session(tok) != "abc" || c.session("x") != "" {
		t.Error("cast link lookup")
	}
}

func TestTVSignIn(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("in")) })
	h := newAuth("viewer", "secret", os.DirFS("web"), openStore(ramDir(t))).wrap(ok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/tv", nil))
	if loc := rec.Header().Get("Location"); loc != "/login?next=/tv" {
		t.Errorf("/tv redirects to %q", loc)
	}
	for _, c := range []struct{ next, want string }{{"/tv", "/tv"}, {"//evil.example", "/"}, {"", "/"}} {
		form := url.Values{"username": {"viewer"}, "password": {"secret"}, "next": {c.next}}
		r := httptest.NewRequest("POST", "/login", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if loc := rec.Header().Get("Location"); loc != c.want {
			t.Errorf("next=%q went to %q, want %q", c.next, loc, c.want)
		}
	}
	for _, p := range []string{"/iptv/x/channels.m3u", "/cast/x/live.m3u8"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		if b, _ := io.ReadAll(rec.Body); string(b) != "in" {
			t.Errorf("%s must reach its own key check, got %d", p, rec.Code)
		}
	}
}

func TestTVSetupScript(t *testing.T) {
	old := version
	defer func() { version = old }()
	for _, tc := range []struct{ v, want string }{{"1.8.1", "VERSION='1.8.1'"}, {"dev", "VERSION='@VERSION@'"}, {"1.8.1'; rm -rf /", "VERSION='@VERSION@'"}} {
		version = tc.v
		rec := httptest.NewRecorder()
		serveTVSetup(rec, httptest.NewRequest("GET", "/tv-setup.sh", nil))
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("version %q: script lacks %s", tc.v, tc.want)
		}
	}
	if !public("/tv-setup.sh") {
		t.Error("a TV's shell cannot sign in, so the setup script must be public")
	}
}
