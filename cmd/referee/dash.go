package main

// The taxi's own dashboard. The stock car serves a page at its own
// address; what the referee alone knows (the score, the place in its class, the running cost, the
// answers it could not use) reaches the car in each /move body, as `dash`.
//
// It is sent only to a taxi with its own URL, and only that taxi's own row, to the URL that taxi
// registered. So no credential is needed to read it, and the car makes no call of its own: the
// referee already calls the car, and the token never leaves the referee.

import (
	"sort"
	"time"
)

// dashRecent is how many events a taxi's dash keeps: its latest deliveries and missed answers.
const dashRecent = 8

// dashEvent is one thing that happened to a taxi, as the referee saw it.
type dashEvent struct {
	At   time.Time `json:"at"`
	Kind string    `json:"kind"` // "delivery" or "missed"
	What string    `json:"what"` // a delivery's points ("+34"), or a miss's reason ("http_503", "timeout")
}

// dashView is a taxi's own row, as the car shows it.
type dashView struct {
	Score      int            `json:"score"`
	Rank       int            `json:"rank"`     // its place among the taxis with their own URL
	Of         int            `json:"of"`       // how many of them
	Windowed   bool           `json:"windowed"` // the rank is by the last minutes' points (rolling.go), not the total
	Points     int            `json:"points"`   // the window's points; 0 while the window is off
	Deliveries int            `json:"deliveries"`
	Asks       int            `json:"asks"`
	Missed     int            `json:"missed"`        // asks with no valid answer
	Why        map[string]int `json:"why,omitempty"` // missed, by reason
	LatencyMs  float64        `json:"latency_ms"`
	Cost       *costView      `json:"cost,omitempty"`   // pricing.go; nil until the taxi is priced
	CostPaid   int            `json:"cost_paid"`        // points the running cost has taken so far
	Recent     []dashEvent    `json:"recent,omitempty"` // newest last
}

// note puts e on v's list of recent events. Called under g.mu.
func (v *Vehicle) note(e dashEvent) {
	v.recent = append(v.recent, e)
	if len(v.recent) > dashRecent {
		v.recent = append([]dashEvent(nil), v.recent[len(v.recent)-dashRecent:]...)
	}
}

// noteMissed counts an ask with no valid answer, by its reason. Called under g.mu.
func (v *Vehicle) noteMissed(why string, at time.Time) {
	if v.why == nil {
		v.why = map[string]int{}
	}
	v.why[why]++
	v.note(dashEvent{At: at.UTC(), Kind: "missed", What: why})
}

// ownRanks is the place of each taxi with its own URL among those taxis, by taxi ID: by the
// window's points while the window is on (the order /watch uses), else by the total score. A tie
// goes to the higher total, then to the name. Called under g.mu.
func (g *Game) ownRanks() (rank map[string]int, points map[string]int) {
	win := g.windows()
	var own []*Vehicle
	for _, v := range g.order {
		if classOf(v) == classOwn {
			own = append(own, v)
		}
	}
	pts := func(v *Vehicle) int {
		if w := win[v.ID]; w != nil {
			return w.Points
		}
		return v.Score
	}
	sort.SliceStable(own, func(i, j int) bool {
		a, b := own[i], own[j]
		if pa, pb := pts(a), pts(b); pa != pb {
			return pa > pb
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		return a.Name < b.Name
	})
	rank, points = make(map[string]int, len(own)), make(map[string]int, len(own))
	for i, v := range own {
		rank[v.ID] = i + 1
		if w := win[v.ID]; w != nil {
			points[v.ID] = w.Points
		}
	}
	return rank, points
}

// dashFor is v's own row. rank and points come from ownRanks, taken once for a tick. Called under g.mu.
func (g *Game) dashFor(v *Vehicle, rank, points map[string]int) *dashView {
	d := &dashView{Score: v.Score, Rank: rank[v.ID], Of: len(rank), Windowed: g.window != 0, Points: points[v.ID],
		Deliveries: v.Deliveries, Asks: v.Asks, Missed: v.Timeouts, LatencyMs: round2(v.LatencyMs),
		Cost: g.pricing.view(v.price), CostPaid: v.CostPaid,
		Recent: append([]dashEvent(nil), v.recent...)}
	if len(v.why) > 0 {
		d.Why = make(map[string]int, len(v.why))
		for k, n := range v.why {
			d.Why[k] = n
		}
	}
	return d
}
