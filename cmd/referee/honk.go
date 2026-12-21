package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"
)

// The honk: the owner honks from the phone, and the big screen pulses the taxi and shows its
// name. /join and /watch give the owner of a hosted taxi a Honk button: POST /honk with the
// taxi's name and token. The referee counts the honk on the taxi, and /state gives each taxi its
// count; the big screen pulses a taxi's dot and shows its name when the count goes up. The sound is
// made in the browsers, never here. Nothing in the game loop or the scoring reads a honk.

// The horns, random per taxi: each
// hosted taxi is dealt one of eleven sounds at random when it is created, and keeps it, through a
// take-back and a restart. Nobody chooses. /state names it; the browsers make it (horn.js).
var horns = []string{"car", "train", "oldschool", "truck", "ship",
	"musical", "scooter", "bus", "clown", "police", "bike"}

// dealHorn picks a taxi's horn. g.mu is held (g.rng is not safe on its own).
func (g *Game) dealHorn() string { return horns[g.rng.Intn(len(horns))] }

// knownHorn reports whether h is one of the eleven.
func knownHorn(h string) bool {
	for _, k := range horns {
		if h == k {
			return true
		}
	}
	return false
}

// honkEvery is the least time between two honks of one taxi.
const honkEvery = 10 * time.Second

var errHonkNotHosted = errors.New("only a hosted taxi honks")

// errTooSoon says how long until the taxi may honk again.
type errTooSoon struct{ wait time.Duration }

func (e errTooSoon) Error() string {
	return fmt.Sprintf("one honk per %s: try again in %d s", honkEvery, e.secs())
}

func (e errTooSoon) secs() int { return int(math.Ceil(e.wait.Seconds())) }

// Honk counts a honk for the hosted taxi with that name, proven by its token, and gives back its
// count. A wrong token or an unknown name is errBadToken; a taxi with its own URL, errHonkNotHosted; a
// honk within honkEvery of the last, errTooSoon.
func (g *Game) Honk(name, token string) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.vehicles[name]
	if v == nil || subtle.ConstantTimeCompare([]byte(token), []byte(v.Token)) != 1 {
		return 0, errBadToken
	}
	if v.Class != classHosted {
		return 0, errHonkNotHosted
	}
	now := g.clock()
	if !v.honked.IsZero() {
		if wait := honkEvery - now.Sub(v.honked); wait > 0 {
			return v.honks, errTooSoon{wait}
		}
	}
	v.honks, v.honked = v.honks+1, now
	return v.honks, nil
}

// serveHonk answers POST /honk: {"name": ..., "token": ...}. 200 with {"honk": <count>} when the
// honk is taken; 403 for a wrong token, a name no taxi has, or a taxi with its own URL; 429 with
// Retry-After within honkEvery of the taxi's last honk; 400 for anything but those two fields.
func serveHonk(g *Game) http.HandlerFunc {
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
		n, err := g.Honk(in.Name, in.Token)
		var soon errTooSoon
		switch {
		case errors.As(err, &soon):
			w.Header().Set("Retry-After", fmt.Sprint(soon.secs()))
			http.Error(w, err.Error(), http.StatusTooManyRequests)
			return
		case err != nil:
			http.Error(w, err.Error(), 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]int{"honk": n})
	}
}
