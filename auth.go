package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	cookieName  = "signalhop_session"
	loginTTL    = 30 * 24 * time.Hour
	maxFailures = 5                // wrong passwords from one address before it is locked out
	lockout     = 15 * time.Minute // how long that lockout lasts
)

// auth is an optional sign-in gate, on only when both env vars are set.
// Sign-ins are kept as hashes in the settings store, so they survive a restart when /config exists.
type auth struct {
	user, pass string
	web        fs.FS
	store      *store

	mu       sync.Mutex
	failures map[string]*failure
}

type failure struct {
	count int
	until time.Time
}

func newAuth(user, pass string, web fs.FS, st *store) *auth {
	a := &auth{user: user, pass: pass, web: web, store: st, failures: map[string]*failure{}}
	switch {
	case user != "" && pass != "":
		log.Printf("Sign-in is on for user %q", user)
	case user != "" || pass != "":
		log.Printf("WARNING: set both SIGNALHOP_USERNAME and SIGNALHOP_PASSWORD to turn on sign-in. Running WITHOUT sign-in.")
	default:
		log.Printf("WARNING: no SIGNALHOP_USERNAME/SIGNALHOP_PASSWORD set. Running without sign-in; anyone who can reach this port can watch TV. Keep it on a trusted home network or VPN.")
	}
	return a
}

func (a *auth) enabled() bool { return a.user != "" && a.pass != "" }

// public paths work without signing in: health check, login page, its styles and the home-screen icon.
func public(p string) bool {
	return p == "/healthz" || p == "/login" || p == "/style.css" || p == "/manifest.webmanifest" || p == "/tv-setup.sh" ||
		strings.HasPrefix(p, "/themes/") || strings.HasPrefix(p, "/icons/") ||
		strings.HasPrefix(p, "/iptv/") || strings.HasPrefix(p, "/cast/") // other apps and cast TVs cannot sign in: these routes check their own secret
}

func (a *auth) wrap(next http.Handler) http.Handler {
	if !a.enabled() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			a.login(w, r)
			return
		}
		if public(r.URL.Path) || a.valid(r) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/hls/") {
			jsonError(w, http.StatusUnauthorized, "sign-in required")
			return
		}
		http.Redirect(w, r, "/login"+nextTV(r.URL.Path), http.StatusSeeOther)
	})
}

// ownPages takes changes only from SignalHop's own pages (and from programs), never from
// another website open in the same browser.
func ownPages(next http.Handler) http.Handler {
	p := http.NewCrossOriginProtection()
	p.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		jsonError(w, http.StatusForbidden, "refused: this came from another website. A proxy in front of SignalHop must pass on the Host header.")
	}))
	return p.Handler(next)
}

// nextTV keeps a TV on its own page through signing in; any other page goes to "/".
func nextTV(p string) string {
	if p == "/tv" {
		return "?next=/tv"
	}
	return ""
}

func hashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

func (a *auth) valid(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	exp, ok := a.store.get().Logins[hashToken(c.Value)]
	return ok && time.Now().Unix() < exp
}

func same(x, y string) bool {
	hx, hy := sha256.Sum256([]byte(x)), sha256.Sum256([]byte(y))
	return subtle.ConstantTimeCompare(hx[:], hy[:]) == 1
}

// locked reports whether this address made too many wrong guesses lately.
func (a *auth) locked(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.failures[ip]
	return f != nil && f.count >= maxFailures && time.Now().Before(f.until)
}

func (a *auth) fail(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.failures[ip]
	if f == nil || time.Now().After(f.until) {
		f = &failure{}
		a.failures[ip] = f
	}
	f.count++
	f.until = time.Now().Add(lockout)
}

func (a *auth) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.ServeFileFS(w, r, a.web, "login.html")
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr) // proxy headers are not trusted
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if a.locked(ip) {
		http.Redirect(w, r, "/login?locked=1"+strings.Replace(nextTV(r.PostFormValue("next")), "?", "&", 1), http.StatusSeeOther)
		return
	}
	userOK := same(r.PostFormValue("username"), a.user)
	passOK := same(r.PostFormValue("password"), a.pass)
	if !userOK || !passOK {
		a.fail(ip)
		time.Sleep(time.Second) // slows password guessing
		http.Redirect(w, r, "/login?failed=1"+strings.Replace(nextTV(r.PostFormValue("next")), "?", "&", 1), http.StatusSeeOther)
		return
	}
	a.mu.Lock()
	delete(a.failures, ip)
	a.mu.Unlock()
	tok := newID()
	now := time.Now()
	err := a.store.update(func(s *settings) {
		if s.Logins == nil {
			s.Logins = map[string]int64{}
		}
		for h, exp := range s.Logins {
			if exp < now.Unix() {
				delete(s.Logins, h)
			}
		}
		s.Logins[hashToken(tok)] = now.Add(loginTTL).Unix()
	})
	if err != nil {
		log.Printf("Sign-in kept in memory only (%v)", err)
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: tok, Path: "/", MaxAge: int(loginTTL.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil,
	})
	http.Redirect(w, r, "/"+strings.TrimPrefix(nextTV(r.PostFormValue("next")), "?next=/"), http.StatusSeeOther)
}
