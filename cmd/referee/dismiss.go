package main

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
)

// Dismissing a hosted taxi, off the map too. The owner's page
// proves the taxi with its token, kept in the page's storage and never shown; the taxi leaves the
// game and the board, and its name is free again. The passenger it carried goes with it.

// Dismiss removes the hosted taxi with that name, proven by its token. A wrong token or an unknown
// name is errBadToken; a taxi with its own URL, errHonkNotHosted: its owner has other ways.
func (g *Game) Dismiss(name, token string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.vehicles[name]
	if v == nil || subtle.ConstantTimeCompare([]byte(token), []byte(v.Token)) != 1 {
		return errBadToken
	}
	if v.Class != classHosted {
		return errHonkNotHosted
	}
	delete(g.vehicles, name)
	for i, o := range g.order {
		if o == v {
			g.order = append(g.order[:i:i], g.order[i+1:]...)
			break
		}
	}
	g.runs.forget(v.ID)
	return nil
}

// serveDismiss answers POST /dismiss: {"name": ..., "token": ...}. 204 when the taxi is removed;
// 403 for a wrong token, a name no taxi has, or a taxi with its own URL; 400 for anything but those
// two fields.
func serveDismiss(g *Game) http.HandlerFunc {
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
		if g.Dismiss(in.Name, in.Token) != nil {
			http.Error(w, errBadToken.Error(), 403)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
