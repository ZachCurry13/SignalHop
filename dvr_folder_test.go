package main

import (
	"reflect"
	"testing"
)

func TestMountedFolders(t *testing.T) {
	mounts := `overlay / overlay rw 0 0
proc /proc proc rw 0 0
/dev/sda1 /config zfs rw 0 0
/dev/sda1 /config/settings.json zfs rw 0 0
pool/plex /media zfs rw 0 0
pool/plex /media zfs rw 0 0
pool/tv /My\040Shows zfs rw 0 0
pool/ro /readonly zfs ro 0 0
tmpfs /tmp/hls tmpfs rw 0 0
shm /dev/shm tmpfs rw 0 0
/dev/sda1 /etc/hosts zfs rw 0 0`
	ok := func(p string) bool { return p != "/readonly" }
	got := mountedFolders(mounts, []string{"/config", "/tmp/hls", "/recordings"}, ok)
	if want := []string{"/media", "/My Shows"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
