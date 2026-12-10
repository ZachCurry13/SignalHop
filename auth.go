package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	cookieName = "signalhop_session"
	loginTTL   = 30 * 24 * time.Hour
)

// auth is an optional sign-in gate, on only when both env vars are set.
// Tokens live in memory, so a restart signs everyone out.
type auth struct {
	user, pass string
	web        fs.FS

	mu     sync.Mutex
	tokens map[string]time.Time
}

func newAuth(user, pass string, web fs.FS) *auth {
	a := &auth{user: user, pass: pass, web: web, tokens: map[string]time.Time{}}
	switch {
	case user != "" && pass != "":
		log.Printf("Sign-in is on for user %q", user)
	case user != "" || pass != "":
		log.Printf("WARNING: set both SIGNALHOP_USERNAME and SIGNALHOP_PASSWORD to turn on sign-in. Running WITHOUT sign-in.")
	default:
		log.Printf("WARNING: no SIGNALHOP_USERNAME/SIGNALHOP_PASSWORD set. Running without sign-in; anyone who can reach this port can watch TV. Keep it on your home network or VPN.")
	}
	return a
}

func (a *auth) enabled() bool { return a.user != "" && a.pass != "" }

// public paths work without signing in: health check, login page and its styles.
func public(p string) bool {
	return p == "/healthz" || p == "/login" || p == "/style.css" || strings.HasPrefix(p, "/themes/")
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
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
}

func (a *auth) valid(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.tokens[c.Value]
	if ok && time.Now().After(exp) {
		delete(a.tokens, c.Value)
		return false
	}
	return ok
}

func same(x, y string) bool {
	hx, hy := sha256.Sum256([]byte(x)), sha256.Sum256([]byte(y))
	return subtle.ConstantTimeCompare(hx[:], hy[:]) == 1
}

func (a *auth) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.ServeFileFS(w, r, a.web, "login.html")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	userOK := same(r.PostFormValue("username"), a.user)
	passOK := same(r.PostFormValue("password"), a.pass)
	if !userOK || !passOK {
		time.Sleep(time.Second) // slows password guessing
		http.Redirect(w, r, "/login?failed=1", http.StatusSeeOther)
		return
	}
	tok := newID()
	a.mu.Lock()
	a.tokens[tok] = time.Now().Add(loginTTL)
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: tok, Path: "/", MaxAge: int(loginTTL.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
