package main

// The phone's taxi card: after joining, the join page shows its hosted
// taxi's score and its place in its class, and points to the laptop's way in for the full
// dashboard. It reads GET /card?name=<the taxi's name>, about a hundred bytes, in place of /state,
// which is 40 kB at 120 taxis (a load check): the room's network is the first limit.
//
// The card is cut from the State the tick already built for /state (publish), so a read takes no
// game lock and builds nothing new. Its place is the phone board's (watch.js rows): the taxi's
// own class, parked taxis left off except this one, by the window's place while the window is on,
// else by score, then by name.

import (
	"encoding/json"
	"net/http"
)

type cardView struct {
	Class string `json:"class"`
	Score int    `json:"score"`
	// The points of the last WindowMin minutes, which the place is by; only while the window is on.
	Points    *int `json:"points,omitempty"`
	WindowMin int  `json:"window_min,omitempty"`
	Place     int  `json:"place"`
	Of        int  `json:"of"`
}

// cardOf is the card of the taxi with this name in s; false when s does not list it.
func cardOf(s *State, name string) (cardView, bool) {
	var me *vehicleState
	for i := range s.Vehicles {
		if s.Vehicles[i].Name == name {
			me = &s.Vehicles[i]
			break
		}
	}
	if me == nil {
		return cardView{}, false
	}
	c := cardView{Class: me.Class, Score: me.Score, Place: 1, Of: 1}
	if me.Window != nil && s.WindowMin > 0 {
		p := me.Window.Points
		c.Points, c.WindowMin = &p, s.WindowMin
	}
	for i := range s.Vehicles {
		u := &s.Vehicles[i]
		if u == me || u.Class != me.Class || u.Parked {
			continue
		}
		c.Of++
		if ahead(u, me) {
			c.Place++
		}
	}
	return c, true
}

// ahead says whether a stands above b on the phone's board (watch.js rows).
func ahead(a, b *vehicleState) bool {
	if a.Window != nil && b.Window != nil {
		return a.Window.Rank < b.Window.Rank
	}
	if a.Score != b.Score {
		return a.Score > b.Score
	}
	return a.Name < b.Name
}

// ServeCard answers GET /card?name=... from the tick's State: 404 when no taxi has the name.
func (g *Game) ServeCard(w http.ResponseWriter, r *http.Request) {
	s := g.stateLast.Load()
	if s == nil {
		g.publish() // before the first tick only
		if s = g.stateLast.Load(); s == nil {
			http.Error(w, "state not ready", 503)
			return
		}
	}
	c, ok := cardOf(s, r.URL.Query().Get("name"))
	if !ok {
		http.Error(w, "no such taxi", 404)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(c)
}
