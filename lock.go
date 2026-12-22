package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"sync"
	"time"
)

// A PIN lock for chosen channels, for kids: playing one in the page or on the TV asks
// for the PIN. Links for other apps (IPTV, the Plex tuner) are not covered.
type lockConf struct {
	Salt     string   `json:"salt,omitempty"`
	Hash     string   `json:"hash,omitempty"` // sha256(salt+PIN); empty: no lock
	Channels []string `json:"channels,omitempty"`
}

var pinRe = regexp.MustCompile(`^[0-9]{4,8}$`)

type channelLock struct {
	st    *store
	mu    sync.Mutex
	fails int
	until time.Time // after 5 wrong PINs, a minute's wait
}

var locks = &channelLock{}

func pinHash(salt, pin string) string {
	h := sha256.Sum256([]byte(salt + pin))
	return hex.EncodeToString(h[:])
}

// check says whether pin opens the lock; wrong guesses are slowed down.
func (l *channelLock) check(c lockConf, pin string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Now().Before(l.until) {
		return errors.New("too many wrong PINs; wait a minute")
	}
	if pin != "" && subtle.ConstantTimeCompare([]byte(pinHash(c.Salt, pin)), []byte(c.Hash)) == 1 {
		l.fails = 0
		return nil
	}
	if pin != "" {
		if l.fails++; l.fails >= 5 {
			l.fails, l.until = 0, time.Now().Add(time.Minute)
		}
		return errors.New("wrong PIN")
	}
	return errors.New("this channel is locked: enter the PIN")
}

// allow checks a channel about to play.
func (l *channelLock) allow(channel, pin string) error {
	if l.st == nil {
		return nil
	}
	c := l.st.get().Lock
	if c.Hash == "" || !contains(c.Channels, channel) {
		return nil
	}
	return l.check(c, pin)
}

// allowPlay checks a play request: a locked channel, or a recording made from one.
// Antenna readings play no picture, so they are not locked.
func (l *channelLock) allowPlay(req playRequest, d *dvr) error {
	if req.Quality == "antenna" {
		return nil
	}
	ch := req.Channel
	if req.Recording != "" {
		ch = ""
		if d != nil {
			d.store.read(func(db *dvrDB) {
				if j := db.job(req.Recording); j != nil {
					ch = j.Channel
				}
			})
		}
	}
	return l.allow(ch, req.Pin)
}

func registerLock(mux *http.ServeMux, st *store) {
	locks.st = st
	view := func(c lockConf) map[string]any {
		return map[string]any{"on": c.Hash != "", "channels": append([]string{}, c.Channels...)} // [] when empty, never null
	}
	mux.HandleFunc("GET /api/lock", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, view(st.get().Lock)) })
	// Set, change or remove the lock; once a PIN is set, changes need it.
	mux.HandleFunc("POST /api/lock", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Pin, NewPin string
			Channels    []string
			Off         bool
		}
		if !readBody(w, r, &req) {
			return
		}
		old := st.get().Lock
		if old.Hash != "" {
			if req.Pin == "" {
				jsonError(w, http.StatusForbidden, "enter the current PIN")
				return
			}
			if err := locks.check(old, req.Pin); err != nil {
				jsonError(w, http.StatusForbidden, err.Error())
				return
			}
		}
		for _, ch := range req.Channels {
			if !channelRe.MatchString(ch) {
				jsonError(w, http.StatusBadRequest, "bad channel")
				return
			}
		}
		c := lockConf{Salt: old.Salt, Hash: old.Hash, Channels: req.Channels}
		switch {
		case req.Off:
			c = lockConf{}
		case req.NewPin != "":
			if !pinRe.MatchString(req.NewPin) {
				jsonError(w, http.StatusBadRequest, "the PIN must be 4 to 8 digits")
				return
			}
			b := make([]byte, 16)
			rand.Read(b)
			c.Salt = hex.EncodeToString(b)
			c.Hash = pinHash(c.Salt, req.NewPin)
		case old.Hash == "":
			jsonError(w, http.StatusBadRequest, "choose a PIN")
			return
		}
		if err := st.update(func(s *settings) { s.Lock = c }); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, view(c))
	})
}
