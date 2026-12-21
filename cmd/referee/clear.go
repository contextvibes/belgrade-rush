package main

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
)

// Clearing the game. The host's console removes every taxi, hosted and own, from the game, the board, /state
// and the read schedule, to start the day clean. Questions and the lunch clock are left as they are.
// The snapshot is saved at once, so a restart does not bring the taxis back. A participant's page
// finds its taxi missing on its next read and says so (watch.js, join.js).

// Clear removes every taxi and returns how many there were. A carried passenger goes with its taxi,
// as in Dismiss; the passengers waiting at the stops stay.
func (g *Game) Clear() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := len(g.order)
	for _, v := range g.order {
		delete(g.vehicles, v.Name)
		g.runs.forget(v.ID)
	}
	g.order = nil
	return n
}

// serveClear answers POST /game/clear, with the host key: 200 {"removed": n}, then save. 403 without
// a host key set on the dispatch, or with a wrong or missing one.
func serveClear(g *Game, hostKey string, save func()) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if hostKey == "" {
			http.Error(w, "this dispatch has no host key (-host-key), so nobody can clear the game", 403)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Host-Key")), []byte(hostKey)) != 1 {
			http.Error(w, "wrong or missing host key", 403)
			return
		}
		n := g.Clear()
		save()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(map[string]int{"removed": n})
	}
}
