package main

import (
	"bytes"
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func TestPageParts(t *testing.T) {
	web, _ := fs.Sub(webFS, "web")
	page, err := buildPage(web)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(page, []byte("<!--include")) {
		t.Fatal("a part was left out")
	}
	for _, id := range []string{`id="settings"`, `data-page="tuner"`, `id="antenna"`, `id="recordings"`, `id="guide"`, `id="lock-list"`} {
		if !bytes.Contains(page, []byte(id)) {
			t.Fatalf("page has no %s", id)
		}
	}
}

// The background script must keep the page's own files for when SignalHop is down, and never
// answer for the server: a kept /healthz said "up" for ever, so the offline screen never showed.
func TestServiceWorkerKeeps(t *testing.T) {
	src, err := webFS.ReadFile("web/sw.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const PAGE = /(.+)/;`).FindSubmatch(src)
	if m == nil {
		t.Fatal("sw.js has no PAGE pattern")
	}
	page := regexp.MustCompile(strings.ReplaceAll(string(m[1]), `\/`, "/"))
	for _, html := range []string{"web/index.html", "web/tv.html"} {
		b, err := webFS.ReadFile(html)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range regexp.MustCompile(`(?:src|href)="(/[^"]+)"`).FindAllSubmatch(b, -1) {
			if !page.Match(f[1]) {
				t.Errorf("%s loads %s, which is not kept", html, f[1])
			}
		}
	}
	for _, p := range []string{"/healthz", "/login", "/api/status", "/api/play", "/hls/0123/live.m3u8", "/hls/0123/seg00001.ts", "/rec/x.mkv", "/cast/0123/live.m3u8"} {
		if page.MatchString(p) {
			t.Errorf("%s would be answered from the copy", p)
		}
	}
}

// A comment once swallowed the rest of the line, and with it the CC and color buttons.
func TestTVKeys(t *testing.T) {
	src, err := webFS.ReadFile("web/tv-keys.js")
	if err != nil {
		t.Fatal(err)
	}
	code := regexp.MustCompile(`//.*`).ReplaceAllString(string(src), "")
	for _, k := range []string{"461: 'back'", "415: 'play'", "19: 'pause'", "417: 'ff'", "412: 'rew'", "413: 'stop'", "416: 'rec'", "457: 'info'",
		"460: 'cc'", "403: 'red'", "404: 'green'", "405: 'yellow'", "406: 'blue'"} {
		if !strings.Contains(code, k) {
			t.Errorf("the remote's button %s does nothing", k)
		}
	}
}

// A page's scripts share their names: of two functions with one name, the later replaces the first without a word.
func TestScriptNamesOnce(t *testing.T) {
	name := regexp.MustCompile(`(?m)^(?:async )?(?:function|const|let|var|class) (\w+)`)
	for _, page := range []string{"index.html", "tv.html"} {
		html, err := webFS.ReadFile("web/" + page)
		if err != nil {
			t.Fatal(err)
		}
		in := map[string]string{}
		for _, f := range regexp.MustCompile(`src="(/[\w-]+\.js)"`).FindAllSubmatch(html, -1) {
			src, err := webFS.ReadFile("web" + string(f[1]))
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range name.FindAllSubmatch(src, -1) {
				if other := in[string(m[1])]; other != "" {
					t.Errorf("%s: %s is declared in %s and in %s", page, m[1], other, f[1])
				}
				in[string(m[1])] = string(f[1])
			}
		}
		if len(in) < 50 {
			t.Errorf("%s: only %d names found", page, len(in))
		}
	}
}

// Old TV browsers (webOS 4 has Chrome 53) stop at the first thing they do not know,
// so the TV page's scripts keep to old JavaScript.
func TestTVScriptsAreOld(t *testing.T) {
	html, err := webFS.ReadFile("web/tv.html")
	if err != nil {
		t.Fatal(err)
	}
	newer := regexp.MustCompile("=>|`|\\?\\.[a-zA-Z(\\[]|\\?\\?|\\.\\.\\.[a-zA-Z\\[(]|\\b(?:let|const|async|await|class)\\s|\\.(?:includes|padStart|padEnd|finally|append|flat|flatMap|replaceChildren|replaceAll)\\(")
	text := regexp.MustCompile(`//.*|'(?:[^'\\\n]|\\.)*'`)
	for _, f := range regexp.MustCompile(`src="(/[^"]+\.js)"`).FindAllSubmatch(html, -1) {
		src, err := webFS.ReadFile("web" + string(f[1]))
		if err != nil {
			t.Errorf("tv.html loads %s: %v", f[1], err)
			continue
		}
		for n, line := range strings.Split(string(src), "\n") {
			if m := newer.FindString(text.ReplaceAllString(line, "")); m != "" {
				t.Errorf("%s:%d uses %q: %s", f[1], n+1, m, strings.TrimSpace(line))
			}
		}
	}
}
