package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMoveFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.mkv")
	os.WriteFile(src, []byte("video"), 0o644)
	dst := filepath.Join(dir, "b.mkv")
	if err := moveFile(src, dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "video" {
		t.Fatal("content lost")
	}
	if _, err := os.Stat(src); err == nil {
		t.Fatal("source left behind")
	}
	if err := moveFile(filepath.Join(dir, "none"), filepath.Join(dir, "c")); err == nil {
		t.Fatal("missing source should fail")
	}
	if err := moveFile(dst, filepath.Join(dir, "nodir", "x")); err == nil {
		t.Fatal("missing folder should fail")
	}
}
