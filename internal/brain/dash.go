package brain

// The stock car's own dashboard: GET / is a page, GET /dash.json
// the numbers it polls. Score, place, cost and the answers the referee could not use are the
// referee's, and arrive in each /move body as `dash` (cmd/referee/dash.go); the last asks, and what
// the car answered, the car records here in memory. The car still makes no outgoing call, and a
// restart empties the record.

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

//go:embed dash.html
var dashPage []byte

// probeID is the taxi id of the referee's unauthenticated probe.
const probeID = "probe"

// keepAsks is how many /move asks the dashboard remembers.
const keepAsks = 10

// Dash is the referee's row of this taxi: the same JSON as cmd/referee's dashView.
type Dash struct {
	Score      int            `json:"score"`
	Rank       int            `json:"rank"`
	Of         int            `json:"of"`
	Windowed   bool           `json:"windowed"`
	Points     int            `json:"points"`
	Deliveries int            `json:"deliveries"`
	Asks       int            `json:"asks"`
	Missed     int            `json:"missed"`
	Why        map[string]int `json:"why,omitempty"`
	LatencyMs  float64        `json:"latency_ms"`
	Cost       *DashCost      `json:"cost,omitempty"`
	CostPaid   int            `json:"cost_paid"`
	Recent     []DashEvent    `json:"recent,omitempty"`
}

// DashCost is the referee's price of the taxi's service.
type DashCost struct {
	PerMin   float64 `json:"per_min"`
	Band     string  `json:"band"`
	Factor   float64 `json:"factor"`
	Over     bool    `json:"over"`
	Why      string  `json:"why,omitempty"`
	Readable bool    `json:"readable"`
}

// DashEvent is a delivery or a missed answer the referee saw.
type DashEvent struct {
	At   time.Time `json:"at"`
	Kind string    `json:"kind"`
	What string    `json:"what"`
}

// Ask is one /move this car received and what it answered.
type Ask struct {
	At         time.Time `json:"at"`
	Name       string    `json:"name,omitempty"`
	Landmark   string    `json:"landmark"`
	Passengers int       `json:"passengers"`
	Answer     MoveResp  `json:"answer"`
	Ms         float64   `json:"ms"`
}

// dashboard is what the car remembers: the referee's latest row, and its own last asks.
type dashboard struct {
	mu    sync.Mutex
	name  string
	dash  *Dash
	asks  []Ask // newest last
	count int   // every ask, not only the ones kept
	since time.Time
}

func (d *dashboard) record(in MoveReq, out MoveResp, took time.Duration) {
	if in.You.ID == probeID {
		return // the referee's privacy probe (cmd/referee/proof.go) is not a game ask
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if in.You.Name != "" {
		d.name = in.You.Name
	}
	if in.Dash != nil {
		d.dash = in.Dash
	}
	d.count++
	d.asks = append(d.asks, Ask{At: time.Now().UTC(), Name: in.You.Name, Landmark: in.You.At, Passengers: len(in.Passengers),
		Answer: out, Ms: float64(took.Microseconds()) / 1000})
	if len(d.asks) > keepAsks {
		d.asks = append([]Ask(nil), d.asks[len(d.asks)-keepAsks:]...)
	}
}

// dashJSON is /dash.json: a reader that has had no ask yet gets Asked 0 and no Dash.
type dashJSON struct {
	Name     string `json:"name,omitempty"`
	Strategy string `json:"strategy"`
	Since    string `json:"since"`
	Asked    int    `json:"asked"` // asks since this instance started
	Dash     *Dash  `json:"dash,omitempty"`
	Asks     []Ask  `json:"asks"` // newest first
}

func (d *dashboard) serveJSON(strategy string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		out := dashJSON{Name: d.name, Strategy: strategy, Since: d.since.Format(time.RFC3339), Asked: d.count, Dash: d.dash,
			Asks: make([]Ask, 0, len(d.asks))}
		for i := len(d.asks) - 1; i >= 0; i-- {
			out.Asks = append(out.Asks, d.asks[i])
		}
		d.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(out)
	}
}

func servePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(dashPage)
}
