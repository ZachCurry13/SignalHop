package main

import (
	"bytes"
	"io/fs"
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
