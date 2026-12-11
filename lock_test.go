package main

import "testing"

func TestChannelLock(t *testing.T) {
	c := lockConf{Salt: "s", Hash: pinHash("s", "1234"), Channels: []string{"5.1"}}
	l := &channelLock{}
	if err := l.check(c, ""); err == nil {
		t.Fatal("no PIN should be refused")
	}
	if err := l.check(c, "1234"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		l.check(c, "0000")
	}
	if err := l.check(c, "1234"); err == nil {
		t.Fatal("the right PIN should wait after 5 wrong ones")
	}
}
