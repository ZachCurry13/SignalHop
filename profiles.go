package main

import (
	"maps"
	"net/http"
	"regexp"
)

// Profiles: favorites, hidden channels and resume points for each person in the house.
// Without one picked, a browser keeps its own favorites, as before.
type profile struct {
	Favs   []string `json:"favs"`
	Hidden []string `json:"hidden"`
}

var profileRe = regexp.MustCompile(`^[\p{L}0-9 ]{1,20}$`)

func registerProfiles(mux *http.ServeMux, st *store, d *dvr) {
	mux.HandleFunc("GET /api/profiles", func(w http.ResponseWriter, _ *http.Request) {
		p := st.get().Profiles
		if p == nil {
			p = map[string]profile{}
		}
		writeJSON(w, http.StatusOK, p)
	})
	mux.HandleFunc("POST /api/profiles", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name   string
			Remove bool
			profile
		}
		if !readBody(w, r, &req) {
			return
		}
		if !profileRe.MatchString(req.Name) {
			jsonError(w, http.StatusBadRequest, "a name of 1 to 20 letters or digits")
			return
		}
		for _, list := range [][]string{req.Favs, req.Hidden} {
			for _, ch := range list {
				if !channelRe.MatchString(ch) {
					jsonError(w, http.StatusBadRequest, "bad channel")
					return
				}
			}
		}
		var out map[string]profile
		full := false
		err := st.update(func(s *settings) {
			if s.Profiles == nil {
				s.Profiles = map[string]profile{}
			}
			if _, ok := s.Profiles[req.Name]; !ok && !req.Remove && len(s.Profiles) >= 10 {
				full = true
				return
			}
			if req.Remove {
				delete(s.Profiles, req.Name)
			} else {
				s.Profiles[req.Name] = req.profile
			}
			out = maps.Clone(s.Profiles) // sent after the lock is let go
		})
		if full {
			jsonError(w, http.StatusConflict, "10 people at most; remove one first")
			return
		}
		if err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if req.Remove && d != nil { // someone new with this name starts fresh
			saveIgnoringDamage(d.store.update(func(db *dvrDB) {
				for _, j := range db.Jobs {
					delete(j.Positions, req.Name)
				}
			}))
		}
		writeJSON(w, http.StatusOK, out)
	})
}
