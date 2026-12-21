package main

// A hosted taxi's own dashboard. A laptop on the join page can take
// a hosted taxi on purpose, and then gets a dashboard like the stock car's (dash.go,
// internal/brain/dash.html): its score, its place in its class, its fares and missed answers, and
// the latest asks. A hosted taxi has no address of its own to serve a page from, so the referee
// serves the numbers at GET /dash?name=<the taxi's name> and the page is /join/dash.html.
//
// It adds no call to the hosted service. The asks are the ones the referee already makes: it keeps
// the last hostedAsks of each hosted taxi, under the lock it already holds when the answer comes
// in (ask in game.go). A read of /dash takes its place from the tick's State, as /card does, and
// takes the game lock only to copy that one taxi's counters and lists. It has no running cost:
// a hosted taxi is not priced.

import (
	"encoding/json"
	"net/http"
	"time"
)

// hostedAsks is how many asks a hosted taxi's dashboard keeps: the stock car keeps 10 (keepAsks).
const hostedAsks = 10

// hostedAsk is one ask the referee sent a hosted taxi, and what came back.
type hostedAsk struct {
	At         time.Time `json:"at"`
	Landmark   string    `json:"landmark"`
	Passengers int       `json:"passengers"` // how many passengers waited in the city, as the ask said
	Answer     MoveResp  `json:"answer"`     // empty when the answer was missed
	Missed     string    `json:"missed,omitempty"`
	Ms         float64   `json:"ms"`
}

// noteAsk puts a on v's list of asks. Called under g.mu.
func (v *Vehicle) noteAsk(a hostedAsk) {
	v.asks = append(v.asks, a)
	if len(v.asks) > hostedAsks {
		v.asks = append([]hostedAsk(nil), v.asks[len(v.asks)-hostedAsks:]...)
	}
}

// hostedDash is /dash: a hosted taxi's row, in the stock car's words where they are the same.
type hostedDash struct {
	Name     string `json:"name"`
	Strategy string `json:"strategy"`
	Horn     string `json:"horn,omitempty"`
	Parked   bool   `json:"parked,omitempty"`
	Score    int    `json:"score"`
	// The place in the hosted class, as /card and /watch give it: by the window's points while
	// the window is on, else by the score.
	Place      int            `json:"place"`
	Of         int            `json:"of"`
	WindowMin  int            `json:"window_min,omitempty"`
	Points     *int           `json:"points,omitempty"`
	Deliveries int            `json:"deliveries"`
	Asked      int            `json:"asked"`  // every ask since the taxi joined, not only the ones kept
	Missed     int            `json:"missed"` // asks with no valid answer
	Why        map[string]int `json:"why,omitempty"`
	LatencyMs  float64        `json:"latency_ms"`
	Recent     []dashEvent    `json:"recent"` // its latest fares and missed answers, newest last
	Asks       []hostedAsk    `json:"asks"`   // newest first
}

// hostedDashOf is the dashboard of the hosted taxi with this name: its place from s, the rest from
// the game. false when s does not list it as hosted, or the game no longer has it.
func (g *Game) hostedDashOf(s *State, name string) (hostedDash, bool) {
	c, ok := cardOf(s, name)
	if !ok || c.Class != classHosted {
		return hostedDash{}, false
	}
	d := hostedDash{Name: name, Place: c.Place, Of: c.Of, WindowMin: c.WindowMin, Points: c.Points}
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.vehicles[name]
	if v == nil || v.Class != classHosted {
		return hostedDash{}, false
	}
	d.Strategy, d.Horn, d.Parked, d.Score = v.Settings.Strategy, v.Horn, v.Parked, v.Score
	d.Deliveries, d.Asked, d.Missed, d.LatencyMs = v.Deliveries, v.Asks, v.Timeouts, round2(v.LatencyMs)
	d.Recent = append([]dashEvent{}, v.recent...)
	d.Asks = make([]hostedAsk, 0, len(v.asks))
	for i := len(v.asks) - 1; i >= 0; i-- {
		d.Asks = append(d.Asks, v.asks[i])
	}
	if len(v.why) > 0 {
		d.Why = make(map[string]int, len(v.why))
		for k, n := range v.why {
			d.Why[k] = n
		}
	}
	return d, true
}

// ServeHostedDash answers GET /dash?name=...: 404 when no hosted taxi has the name. Like /card it
// needs no token: the score and the place are on the boards already, and nothing here changes
// the taxi.
func (g *Game) ServeHostedDash(w http.ResponseWriter, r *http.Request) {
	s := g.stateLast.Load()
	if s == nil {
		g.publish() // before the first tick only
		if s = g.stateLast.Load(); s == nil {
			http.Error(w, "state not ready", 503)
			return
		}
	}
	d, ok := g.hostedDashOf(s, r.URL.Query().Get("name"))
	if !ok {
		http.Error(w, "no such hosted taxi", 404)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(d)
}
