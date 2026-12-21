// Package brain holds the four strategies a taxi can drive by: the simulated
// audience of cmd/bots, and the hosted-taxi service of cmd/hosted,
// which drives every taxi registered with no URL. One copy, so a bot and a
// hosted taxi on the same strategy decide alike.
package brain

import (
	"encoding/json"
	"io"
	"math/rand"
	"net/http"
	"time"
)

// The strategies, by name. A bot's strategy is its index mod 4, in this order.
const (
	Greedy  = "greedy"  // best fare here, else best fare per second of driving, shared with rivals
	Nearest = "nearest" // take anything, else drive to the closest waiting passenger
	Random  = "random"  // any passenger here, else any landmark
	Sleepy  = "sleepy"  // greedy, with a cold start now and then
)

// Strategies lists every strategy, in a bot's index order.
var Strategies = []string{Greedy, Nearest, Random, Sleepy}

// Known reports whether s names a strategy.
func Known(s string) bool {
	for _, k := range Strategies {
		if s == k {
			return true
		}
	}
	return false
}

type Passenger struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
	Fare int    `json:"fare"`
}

// Settings is what the referee keeps for a hosted taxi and sends in its /move
// body; a taxi with its own URL gets none.
type Settings struct {
	Strategy string `json:"strategy"`
}

// MoveReq is the part of the referee's /move body a strategy reads.
type MoveReq struct {
	You struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		At   string `json:"at"`
	} `json:"you"`
	Passengers []Passenger        `json:"passengers"`
	TravelS    map[string]float64 `json:"travel_s"`
	RivalsAt   map[string]int     `json:"rivals_at"`
	Settings   *Settings          `json:"settings,omitempty"`
	Dash       *Dash              `json:"dash,omitempty"` // the referee's row of this taxi, for the car's dashboard (dash.go)
}

type MoveResp struct {
	Action    string `json:"action"`
	Passenger string `json:"passenger,omitempty"`
	Landmark  string `json:"landmark,omitempty"`
}

// Decide is one turn of strategy s. An unknown name drives as greedy.
func Decide(s string, in MoveReq) MoveResp {
	var here []Passenger
	for _, p := range in.Passengers {
		if p.From == in.You.At {
			here = append(here, p)
		}
	}
	switch s {
	case Nearest:
		if len(here) > 0 {
			return MoveResp{Action: "pickup", Passenger: here[0].ID}
		}
		best, bestT := "", 1e9
		for _, p := range in.Passengers {
			if t, ok := in.TravelS[p.From]; ok && t < bestT {
				best, bestT = p.From, t
			}
		}
		if best != "" {
			return MoveResp{Action: "goto", Landmark: best}
		}
	case Random:
		if len(here) > 0 {
			return MoveResp{Action: "pickup", Passenger: here[rand.Intn(len(here))].ID}
		}
		for l := range in.TravelS { // map order is random
			return MoveResp{Action: "goto", Landmark: l}
		}
	default: // greedy and sleepy
		if len(here) > 0 {
			best := here[0]
			for _, p := range here {
				if p.Fare > best.Fare {
					best = p
				}
			}
			return MoveResp{Action: "pickup", Passenger: best.ID}
		}
		best, bestV := "", 0.0
		for _, p := range in.Passengers {
			t, ok := in.TravelS[p.From]
			if !ok {
				continue
			}
			if v := float64(p.Fare) / (t + 5) / float64(1+in.RivalsAt[p.From]); v > bestV {
				best, bestV = p.From, v
			}
		}
		if best != "" {
			return MoveResp{Action: "goto", Landmark: best}
		}
	}
	return MoveResp{Action: "wait"}
}

// Nap is the sleepy strategy's cold start: up to 1.3 s, longer than the
// referee's default brain timeout now and then. Other strategies answer at once.
func Nap(s string) {
	if s == Sleepy {
		time.Sleep(time.Duration(rand.Intn(1300)) * time.Millisecond)
	}
}

// Hosted is the hosted-taxi service's handler: POST /t/{id}/move for any
// number of taxis. It keeps no state and checks no token. The strategy comes
// in the body's settings, which only the referee sends; none drives as greedy,
// and a name it does not know is a 400.
func Hosted() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /t/{id}/move", func(w http.ResponseWriter, r *http.Request) {
		var in MoveReq
		if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		s := Greedy
		if in.Settings != nil && in.Settings.Strategy != "" {
			s = in.Settings.Strategy
		}
		if !Known(s) {
			http.Error(w, "unknown strategy", 400)
			return
		}
		Nap(s)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Decide(s, in))
	})
	return mux
}

// Car is the stock car's handler (cmd/car): POST /move for one taxi that always
// drives by strategy s, and its own dashboard, GET / and GET /dash.json (dash.go). It reads no
// settings, makes no call, and keeps in memory only what the dashboard shows.
func Car(s string) http.Handler {
	d := &dashboard{since: time.Now().UTC()}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /move", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var in MoveReq
		if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in) != nil {
			http.Error(w, "bad request", 400)
			return
		}
		Nap(s)
		out := Decide(s, in)
		d.record(in, out, time.Since(start))
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("GET /{$}", servePage)
	mux.HandleFunc("GET /dash.json", d.serveJSON(s))
	return mux
}
