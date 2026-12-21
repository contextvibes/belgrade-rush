package main

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// Parking: a hosted taxi stops when its phone leaves, and resumes when it comes back. /join and /watch signal the referee while
// they are open and in front: POST /here with the taxi's name and token, at once on load, at once
// when the page comes back to the front, and every minute between. A hosted taxi with no signal for
// parkAfter parks: the referee stops asking it, and the boards leave it off. It stays on /state,
// marked parked, so its pages never take it for gone; it keeps its name, token and score. The next
// signal brings it back. A locked or pocketed phone sends nothing, so it counts as gone.
//
// Only a hosted taxi parks. A restart sets every hosted taxi's last signal to the restart, so none
// parks for parkAfter after it; one parked before it stays parked, and on /state.

// parkAfter is how long a hosted taxi drives with no page open on it.
const parkAfter = 5 * time.Minute

// here records a signal: the taxi's page is open. A parked taxi drives again from its next turn.
// g.mu is held.
func (g *Game) here(v *Vehicle) {
	if v.Class != classHosted {
		v.Parked = false // a taxi re-pointed to its own URL never stays parked
		return
	}
	v.seen, v.Parked = g.clock(), false
}

// park reports whether a taxi is parked, parking it first if its time has come: hosted, idle, and
// no signal for parkAfter. step asks no parked taxi. g.mu is held.
func (g *Game) park(v *Vehicle) bool {
	if v.Class != classHosted {
		return false
	}
	if !v.Parked && v.To == "" && !v.pending && g.clock().Sub(v.seen) >= parkAfter {
		v.Parked = true
	}
	return v.Parked
}

// onStreets counts the taxis that are not parked. g.mu is held.
func (g *Game) onStreets() int {
	n := 0
	for _, v := range g.order {
		if !v.Parked {
			n++
		}
	}
	return n
}

// Here is a page's signal for the taxi with that name, proven by its token. A wrong token, or a
// name no taxi has, changes nothing.
func (g *Game) Here(name, token string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.vehicles[name]
	if v == nil || subtle.ConstantTimeCompare([]byte(token), []byte(v.Token)) != 1 {
		return errBadToken
	}
	g.here(v)
	return nil
}

// serveHere answers POST /here: {"name": ..., "token": ...}. 204 when the token is the taxi's;
// 403 when it is not, or no taxi has the name; 400 for anything but those two fields.
func serveHere(g *Game) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name  string `json:"name"`
			Token string `json:"token"`
		}
		dec := json.NewDecoder(io.LimitReader(r.Body, 1024))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.More() || in.Name == "" || in.Token == "" {
			http.Error(w, `want {"name":..., "token":...} and nothing else`, 400)
			return
		}
		if g.Here(in.Name, in.Token) != nil {
			http.Error(w, errBadToken.Error(), 403)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
