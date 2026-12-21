package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/contextvibes/belgrade-rush/internal/brain"
)

// The strategy picker: /join and /watch let the owner
// of a hosted taxi choose how it drives. POST /settings takes the taxi's token and a strategy, and
// nothing else: the token finds the taxi and proves it is yours.

var errBadToken = errors.New("no taxi has that token")

// byToken finds the taxi a token belongs to; nil for none. g.mu is held.
func (g *Game) byToken(token string) *Vehicle {
	if token == "" {
		return nil
	}
	var found *Vehicle
	for _, v := range g.order { // every token is compared, so the time says nothing about which matched
		if subtle.ConstantTimeCompare([]byte(token), []byte(v.Token)) == 1 {
			found = v
		}
	}
	return found
}

// SetStrategy changes the strategy of the hosted taxi the token belongs to. Its next /move body
// carries it, so it drives that way from its next turn; the snapshot keeps it through a restart.
func (g *Game) SetStrategy(token, strategy string) error {
	if !brain.Known(strategy) {
		return fmt.Errorf("unknown strategy %q; want one of %v", strategy, brain.Strategies)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.byToken(token)
	if v == nil {
		return errBadToken
	}
	if v.Class != classHosted {
		return errNotHosted
	}
	v.Settings = brain.Settings{Strategy: strategy}
	g.here(v) // park.go: the page that chose it has it open
	return nil
}

// serveSettings answers POST /settings: {"token": ..., "strategy": ...}. A wrong token is 403;
// an unknown field, a missing one or an unknown strategy is 400; a taxi with its own URL has no
// settings, 400.
func serveSettings(g *Game) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Token    string `json:"token"`
			Strategy string `json:"strategy"`
		}
		dec := json.NewDecoder(io.LimitReader(r.Body, 1024))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.More() || in.Token == "" || in.Strategy == "" {
			http.Error(w, `want {"token":..., "strategy":...} and nothing else`, 400)
			return
		}
		g.mu.Lock()
		known := g.byToken(in.Token) != nil
		g.mu.Unlock()
		if !known {
			http.Error(w, errBadToken.Error(), 403)
			return
		}
		if err := g.SetStrategy(in.Token, in.Strategy); err != nil {
			code := 400
			if errors.Is(err, errBadToken) {
				code = 403
			}
			http.Error(w, err.Error(), code)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"strategy": in.Strategy})
	}
}
