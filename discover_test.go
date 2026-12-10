package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDiscoveryPacket(t *testing.T) {
	reply := hdhrPacket(0x0003, []byte{0x01, 4, 0, 0, 0, 1})
	if !validReply(reply) {
		t.Fatal("well-formed reply rejected")
	}
	reply[5] ^= 0xff
	if validReply(reply) {
		t.Error("reply with bad checksum accepted")
	}
	if validReply(hdhrPacket(0x0002, nil)) || validReply([]byte{0, 3}) {
		t.Error("request or short packet accepted as reply")
	}
}

func TestCloudCandidatesFilters(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`[{"DeviceID":"1234ABCD","LocalIP":"192.0.2.7"},
			{"StorageID":"DVR","LocalIP":"192.0.2.8"},
			{"DeviceID":"BAD","LocalIP":"192.0.2.9; rm -rf /"}]`))
	}))
	defer srv.Close()
	got := cloudCandidates(srv.URL)
	if len(got) != 1 || got[0] != "192.0.2.7" {
		t.Errorf("candidates = %v, want only the tuner with a clean IP", got)
	}
}

func TestProbe(t *testing.T) {
	host := fakeTunerServer(t, `[]`)
	found := probeAll([]string{host, host})
	if len(found) != 1 || found[0].DeviceID != "1234ABCD" || found[0].Tuners != 2 {
		t.Errorf("probeAll = %+v, want one tuner", found)
	}
	notTuner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{}`)) }))
	defer notTuner.Close()
	if _, err := probe(notTuner.Listener.Addr().String()); err == nil {
		t.Error("a non-HDHomeRun web server passed the probe")
	}
}

func TestNoTunerYet(t *testing.T) {
	d := &device{client: http.DefaultClient}
	if _, err := d.channels(false); err != errNoTuner {
		t.Errorf("want errNoTuner, got %v", err)
	}
}

func TestChooseSavesSetting(t *testing.T) {
	dir := t.TempDir()
	st := openStore(dir)
	dev := &device{client: &http.Client{Timeout: time.Second}}
	c := &tunerControl{dev: dev, streams: newManager(t.TempDir(), dev, time.Minute), store: st}
	host := fakeTunerServer(t, `[]`)
	if _, err := c.choose(host); err != nil {
		t.Fatal(err)
	}
	if dev.current().DeviceID != "1234ABCD" {
		t.Error("tuner not switched")
	}
	cfg := openStore(dir).get()
	if cfg.TunerHost != host || cfg.DeviceID != "1234ABCD" {
		t.Errorf("saved settings = %+v", cfg)
	}
}

func TestDamagedSettingsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	os.WriteFile(path, []byte("{broken"), 0o600)
	st := openStore(dir)
	if st.get().TunerHost != "" || st.update(func(s *settings) { s.TunerHost = "192.0.2.1" }) == nil {
		t.Fatal("damaged settings file was accepted or overwritten")
	}
	if data, _ := os.ReadFile(path); string(data) != "{broken" {
		t.Error("damaged file changed")
	}
	if st := openStore(filepath.Join(dir, "missing")); st.usable {
		t.Error("store usable without a config folder")
	}
}
