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

func TestLockAllowPlay(t *testing.T) {
	st := openStore(ramDir(t))
	st.usable = true
	st.update(func(s *settings) { s.Lock = lockConf{Salt: "s", Hash: pinHash("s", "1234"), Channels: []string{"5.1"}} })
	l := &channelLock{st: st}
	if l.allowPlay(playRequest{Channel: "5.1", Quality: "antenna"}, nil) != nil {
		t.Fatal("antenna readings should not need the PIN")
	}
	if l.allowPlay(playRequest{Channel: "5.1", Quality: "high"}, nil) == nil {
		t.Fatal("watching a locked channel should need the PIN")
	}
	if l.allowPlay(playRequest{Channel: "5.1", Quality: "high", Pin: "1234"}, nil) != nil {
		t.Fatal("the right PIN should open it")
	}
	if l.allowPlay(playRequest{Channel: "4.1", Quality: "high"}, nil) != nil {
		t.Fatal("other channels are not locked")
	}
}
