package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSignalHistory(t *testing.T) {
	dir := ramDir(t)
	h := openSigHistory(dir)
	t0 := time.Date(2026, 1, 2, 20, 0, 0, 0, time.UTC)
	h.add("5.1", 80, 90, t0)
	h.add("5.1", 10, 10, t0.Add(30*time.Second)) // within the minute: ignored
	h.add("5.1", 60, 70, t0.Add(2*time.Minute))
	v := h.view("5.1")
	if len(v) != 1 || v[0].Strength != 70 || v[0].Quality != 80 || v[0].Low != 70 {
		t.Fatalf("view: %+v", v)
	}
	if _, err := os.Stat(filepath.Join(dir, "signal-history.json")); err != nil {
		t.Fatal("not saved")
	}
	os.WriteFile(filepath.Join(dir, "signal-history.json"), []byte("{broken"), 0o600)
	h = openSigHistory(dir)
	h.add("5.1", 80, 90, t0.Add(time.Hour))
	if b, _ := os.ReadFile(filepath.Join(dir, "signal-history.json")); string(b) != "{broken" {
		t.Fatal("a damaged file was overwritten")
	}
}
