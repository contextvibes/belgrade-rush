package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"math"
	mrand "math/rand"
	"net/http"
	neturl "net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/contextvibes/belgrade-rush/internal/brain"
)

type Landmark struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
}

// landmarks is the play area of the city the referee was started with (cities.go).
var landmarks = cities[defaultCity]

func landmark(id string) *Landmark {
	for i := range landmarks {
		if landmarks[i].ID == id {
			return &landmarks[i]
		}
	}
	return nil
}

// Route is one directed drive between two landmarks.
type Route struct {
	Dur    float64      // seconds, traffic-aware when it came from Google
	Static float64      // seconds without traffic
	Meters float64      //
	Pts    [][2]float64 // lat, lng
	cum    []float64    // cumulative metres along Pts
}

func (r *Route) prepare() {
	r.cum = make([]float64, len(r.Pts))
	for i := 1; i < len(r.Pts); i++ {
		r.cum[i] = r.cum[i-1] + haversine(r.Pts[i-1][0], r.Pts[i-1][1], r.Pts[i][0], r.Pts[i][1])
	}
}

// at returns the point a fraction f of the way along the route.
func (r *Route) at(f float64) (float64, float64) {
	n := len(r.Pts)
	if f <= 0 || n == 1 {
		return r.Pts[0][0], r.Pts[0][1]
	}
	if f >= 1 {
		return r.Pts[n-1][0], r.Pts[n-1][1]
	}
	target := f * r.cum[n-1]
	i := sort.SearchFloat64s(r.cum, target)
	if i == 0 {
		return r.Pts[0][0], r.Pts[0][1]
	}
	if i >= n {
		return r.Pts[n-1][0], r.Pts[n-1][1]
	}
	t := 0.0
	if seg := r.cum[i] - r.cum[i-1]; seg > 0 {
		t = (target - r.cum[i-1]) / seg
	}
	a, b := r.Pts[i-1], r.Pts[i]
	return a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t
}

func haversine(lat1, lng1, lat2, lng2 float64) float64 {
	const R = 6371000.0
	p1, p2 := lat1*math.Pi/180, lat2*math.Pi/180
	dp, dl := p2-p1, (lng2-lng1)*math.Pi/180
	a := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * R * math.Asin(math.Sqrt(a))
}

type Passenger struct {
	ID      string
	From    string
	To      string
	Fare    int
	Expires time.Time
	rush    *rushState // rush.go: the rush that brought it, or nil
}

type Vehicle struct {
	ID, Name, URL string
	Token         string         // proves ownership on a later registration
	Class         string         // classHosted for a taxi with no URL; empty for one with its own URL
	Settings      brain.Settings // a hosted taxi's: sent in its /move body
	At            string         // landmark when idle, origin while driving
	To            string         // empty when idle
	Depart        time.Time
	Arrive        time.Time
	route         *Route
	Carrying      *Passenger
	Score         int
	Deliveries    int
	Timeouts      int
	Asks          int
	LatencyMs     float64
	pending       bool
	lastAsk       time.Time
	// The proof (proof.go). Not in the snapshot: after a restart every taxi is
	// proven again.
	lastAskOK   bool   // the referee's latest call got a valid answer (observation 3)
	readPrivate bool   // the latest read and probe showed a private service (1 and 2)
	proven      bool   // a fare earns -private-factor
	proofFails  int    // failed checks in a row while proven
	proofWhy    string // why the latest check failed; "" when it passed
	// Pricing (pricing.go). Not in the snapshot: after a restart every taxi is
	// priced again at its first read.
	price    *priceState // the latest read's price; nil: not priced
	costOwed float64     // the part of a point carried to the next minute
	CostPaid int         // points taken by the running cost so far
	boxes    []scoreBox  // rolling.go: the score's change a minute, inside the window
	// The taxi's own dashboard (dash.go). Not in the snapshot: a restart starts them again.
	recent []dashEvent    // its latest deliveries and missed answers
	why    map[string]int // missed answers, by reason
	// A hosted taxi's latest asks (hostdash.go), and how many passengers its ask in flight listed.
	// Not in the snapshot.
	asks       []hostedAsk
	askWaiting int
	// Parking (park.go): a hosted taxi no page has signalled for parkAfter is parked: not asked,
	// off the board, still on /state. seen is not in the snapshot: a restart sets it to then.
	seen   time.Time
	Parked bool
	// The honk (honk.go): how often its owner has honked since the referee started, and when last.
	// Not in the snapshot: a restart starts the count again, and the big screen takes any count it
	// first reads as already heard.
	honks  int
	honked time.Time
	Horn   string // honk.go: a hosted taxi's sound, dealt once when it is created
}

// The wire contract with a brain. POST <url>/move gets MoveReq, answers MoveResp.
type PassengerView struct {
	ID         string  `json:"id"`
	From       string  `json:"from"`
	To         string  `json:"to"`
	Fare       int     `json:"fare"`
	ExpiresInS float64 `json:"expires_in_s"`
}

type MoveReq struct {
	You struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		At    string `json:"at"`
		Score int    `json:"score"`
	} `json:"you"`
	Passengers []PassengerView    `json:"passengers"`
	TravelS    map[string]float64 `json:"travel_s"`  // real seconds from your landmark, now
	RivalsAt   map[string]int     `json:"rivals_at"` // idle vehicles per landmark
	// A hosted taxi's settings, kept here in the referee and sent only to the
	// hosted-taxi service; a taxi with its own URL never gets them.
	Settings *brain.Settings `json:"settings,omitempty"`
	// A taxi with its own URL gets its own row (dash.go), for the dashboard the stock car serves.
	Dash *dashView `json:"dash,omitempty"`
}

type MoveResp struct {
	Action    string `json:"action"` // pickup | goto | wait
	Passenger string `json:"passenger,omitempty"`
	Landmark  string `json:"landmark,omitempty"`
}

type Game struct {
	mu         sync.Mutex
	routes     map[string]*Route
	source     string // "google" or "straight"
	vehicles   map[string]*Vehicle
	order      []*Vehicle
	passengers map[string]*Passenger
	speedup    float64
	timeout    time.Duration
	nextV      int
	nextP      int
	client     *http.Client
	ids        *idTokens  // idtoken.go: the referee's identity on a call to a .run.app taxi
	runs       *runReader // runread.go: the latest read of each Cloud Run taxi's service
	// hostedURL is the hosted-taxi service (cmd/hosted), with no trailing slash.
	// A hosted taxi is asked at <hostedURL>/t/<id>/move. Empty: hosted taxis stand still.
	hostedURL string
	// The proof's numbers (proof.go): the factor and the grace, set from flags in main.
	privateFactor float64
	proofGrace    int
	// Pricing's numbers (pricing.go), set from flags in main, and when the
	// running cost was last taken.
	pricing    pricing
	lastCharge time.Time
	speed      speedRule                        // speed.go: what the answer time does to a fare, set from flags in main
	window     rolling                          // rolling.go: the minutes the boards rank by, set from a flag in main; 0 is off
	clock      func() time.Time                 // the window's clock; a test sets it
	events     *eventLog                        // events.go: nil, so off, unless -events
	logger     func(format string, args ...any) // nil: log.Printf
	rng        *mrand.Rand
	rush       *rushState // rush.go: the last rush; on until its End
	nextRush   time.Time  // rush.go: no rush before this; zero until the first spawn
	// stateJSON is /state's answer, built once per tick by publish. A poll
	// reads these bytes and never takes mu, so many phones cannot slow the tick.
	stateJSON atomic.Pointer[[]byte]
	// stateGz is the gzip of stateJSON, made by the first poll that asks for it after a tick
	// (gzip.go), so the tick itself never pays for it.
	stateGz   atomic.Pointer[stateGzEntry]
	stateGzMu sync.Mutex
	// stateLast is the State those bytes were built from, for the phone's card (card.go),
	// read the same way: once a tick, never under mu.
	stateLast atomic.Pointer[State]
}

func NewGame(routes map[string]*Route, source string, speedup float64, timeout time.Duration) *Game {
	g := &Game{
		routes: routes, source: source, speedup: speedup, timeout: timeout,
		vehicles: map[string]*Vehicle{}, passengers: map[string]*Passenger{},
		client:        brainClient(refusedAddr), // urlguard.go: no private address, no redirect
		ids:           newIDTokens(metadataBase()),
		runs:          newRunReader(defaultReadEvery),
		rng:           mrand.New(mrand.NewSource(time.Now().UnixNano())),
		privateFactor: defaultPrivateFactor, proofGrace: defaultProofGrace,
		pricing: defaultPricing(), lastCharge: time.Now(), speed: defaultSpeed(),
		clock: time.Now,
	}
	g.wire(g.runs)
	return g
}

// wire hands a run reader the proof's probe and check (proof.go), and the
// price each read sets (pricing.go).
func (g *Game) wire(r *runReader) *runReader {
	r.probe = g.probe
	r.onRead = func(id string, rr *runRead) {
		g.judgeRead(id, rr)
		g.priceRead(id, rr)
	}
	return r
}

func (g *Game) route(from, to string) *Route { return g.routes[from+">"+to] }

// congestion is the simulated part of the traffic: every game vehicle already
// on an edge slows the next one down, capped at twice the Google duration.
func (g *Game) congestion(from, to string) float64 {
	n := 0
	for _, v := range g.order {
		if v.To == to && v.At == from {
			n++
		}
	}
	return math.Min(2, 1+0.08*float64(n))
}

func (g *Game) travelReal(from, to string) float64 {
	return g.route(from, to).Dur / g.speedup * g.congestion(from, to)
}

// classHosted marks a taxi registered with no URL: it drives on the hosted
// service, so the referee does not call it itself.
const classHosted = "hosted"

// classOwn is how /state names the other class: a taxi with its own URL. The URL
// guard lets only a Cloud Run URL in (urlguard.go), so it is a Cloud Run car; the
// snapshot keeps it as an empty class, as before.
const classOwn = "own"

// classOf is the class /state gives a taxi: hosted, or own.
func classOf(v *Vehicle) string {
	if v.Class == classHosted {
		return classHosted
	}
	return classOwn
}

var errNameTaken = fmt.Errorf("name is taken; send the token from your first registration")

// errURLTaken is the cap of one taxi per car address (the host of the URL): many taxis
// from one service would take the passengers of everyone else. Hosted taxis have no
// address and are not counted.
var errURLTaken = fmt.Errorf("another taxi already answers at this address: one address, one taxi. Deploy a second service for a second car, or re-register your own name with its token")

// exemptLoopback says a brain URL is a local preview's: with -local-brains, a loopback
// URL is neither priced nor capped, since the bots, the load check and the e2e run
// many cars from one machine. A deploy never sets -local-brains (urlguard.go).
func exemptLoopback(url string) bool { return *localBrains && loopbackBrain(url) }

// hostOf is the car address the cap counts: the lower-case host of the URL.
func hostOf(raw string) string {
	u, err := neturl.Parse(raw)
	if err != nil {
		return strings.ToLower(raw)
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}

// urlTaken says another taxi than self already answers at raw's host. Called under g.mu.
func (g *Game) urlTaken(raw string, self *Vehicle) bool {
	if raw == "" || exemptLoopback(raw) {
		return false
	}
	h := hostOf(raw)
	for _, o := range g.order {
		if o != self && o.Class != classHosted && o.URL != "" && hostOf(o.URL) == h {
			return true
		}
	}
	return false
}

// priceOpen prices a taxi whose URL is not a Cloud Run service (the open class):
// it is never read, so it pays as if at the ceiling, as the guide says. Called under g.mu.
func (g *Game) priceOpen(v *Vehicle) {
	if v.Class == classHosted || v.URL == "" || audience(v.URL) != "" || exemptLoopback(v.URL) {
		return
	}
	s := g.pricing.openPrice()
	v.price = &s
}

// Register adds a vehicle and hands back its token. A name that exists can only
// be pointed at a new URL by whoever holds that token, so a redeploy keeps the
// score and nobody else can take the vehicle over.
func (g *Game) Register(name, url, token string) (*Vehicle, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if v, ok := g.vehicles[name]; ok {
		if subtle.ConstantTimeCompare([]byte(token), []byte(v.Token)) != 1 {
			return nil, errNameTaken
		}
		g.here(v)      // park.go: taken back with its token, so a page has it open
		if url != "" { // an empty URL keeps the taxi's URL and class
			if url != v.URL && g.urlTaken(url, v) {
				return nil, errURLTaken
			}
			if url != v.URL {
				g.unprove(v) // proof.go: the new URL is proven by its own read
				g.unprice(v) // pricing.go: and priced by it
				g.retime(v)  // speed.go: and, with the speed factor on, timed by it
			}
			v.URL, v.Class = url, ""
			g.priceOpen(v)                   // pricing.go: off .run.app, the ceiling
			g.runs.track(v.ID, v.URL, false) // a re-point is read at once
		}
		return v, nil
	}
	if g.urlTaken(url, nil) {
		return nil, errURLTaken
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	g.nextV++
	v := &Vehicle{ID: fmt.Sprintf("v%d", g.nextV), Name: name, URL: url, Token: hex.EncodeToString(b),
		At: landmarks[g.rng.Intn(len(landmarks))].ID}
	if url == "" {
		v.Class = classHosted
		v.Settings = brain.Settings{Strategy: brain.Greedy}
		v.seen = g.clock()    // park.go: the join page that made it has it open
		v.Horn = g.dealHorn() // honk.go: its sound, kept for good
	}
	g.vehicles[name] = v
	g.order = append(g.order, v)
	g.priceOpen(v)
	g.runs.track(v.ID, v.URL, false)
	return v, nil
}

var errNotHosted = fmt.Errorf("only a hosted taxi has settings")

// SetSettings changes a hosted taxi's settings; its next /move body carries them.
// The settings page and its token check call it.
func (g *Game) SetSettings(name string, s brain.Settings) error {
	if !brain.Known(s.Strategy) {
		return fmt.Errorf("unknown strategy %q; want one of %v", s.Strategy, brain.Strategies)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.vehicles[name]
	if v == nil || v.Class != classHosted {
		return errNotHosted
	}
	v.Settings = s
	return nil
}

// Snapshot is what survives a referee restart: who is playing and their scores.
// Passengers and drives in progress are not kept; a vehicle on the road is put
// at its destination and a passenger on board is dropped without a fare.
type Snapshot struct {
	Saved    time.Time     `json:"saved"`
	NextV    int           `json:"next_v"`
	NextP    int           `json:"next_p"`
	Vehicles []SnapVehicle `json:"vehicles"`
	Clock    *savedClock   `json:"clock,omitempty"` // clock.go: set by main's save, not by Snapshot
}

type SnapVehicle struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	URL        string          `json:"url"`
	Token      string          `json:"token"`
	At         string          `json:"at"`
	Score      int             `json:"score"`
	Deliveries int             `json:"deliveries"`
	Timeouts   int             `json:"timeouts"`
	Asks       int             `json:"asks"`
	LatencyMs  float64         `json:"latency_ms"`
	Class      string          `json:"class,omitempty"`
	Settings   *brain.Settings `json:"settings,omitempty"` // a hosted taxi's only
	Parked     bool            `json:"parked,omitempty"`   // park.go: a hosted taxi's only
	Boxes      []scoreBox      `json:"boxes,omitempty"`    // rolling.go: only while the window is on
	Horn       string          `json:"horn,omitempty"`     // honk.go: a hosted taxi's only
}

func (g *Game) Snapshot() Snapshot {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := Snapshot{Saved: time.Now(), NextV: g.nextV, NextP: g.nextP}
	for _, v := range g.order {
		at := v.At
		if v.To != "" {
			at = v.To
		}
		var st *brain.Settings
		if v.Class == classHosted {
			c := v.Settings
			st = &c
		}
		s.Vehicles = append(s.Vehicles, SnapVehicle{v.ID, v.Name, v.URL, v.Token, at,
			v.Score, v.Deliveries, v.Timeouts, v.Asks, v.LatencyMs, v.Class, st, v.Parked,
			g.window.saved(v.boxes, g.clock()), v.Horn})
	}
	return s
}

func (g *Game) Restore(s Snapshot) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.nextV, g.nextP = s.NextV, s.NextP
	for _, sv := range s.Vehicles {
		if landmark(sv.At) == nil || g.vehicles[sv.Name] != nil {
			continue
		}
		v := &Vehicle{ID: sv.ID, Name: sv.Name, URL: sv.URL, Token: sv.Token, At: sv.At,
			Score: sv.Score, Deliveries: sv.Deliveries, Timeouts: sv.Timeouts, Asks: sv.Asks, LatencyMs: sv.LatencyMs,
			Class: sv.Class, boxes: g.window.saved(sv.Boxes, g.clock())}
		if v.Class == classHosted {
			v.Settings = brain.Settings{Strategy: brain.Greedy} // a snapshot from before 3.1 has none
			if sv.Settings != nil && brain.Known(sv.Settings.Strategy) {
				v.Settings = *sv.Settings
			}
			// park.go: a parked taxi stays parked, on /state, until a page signals it; every
			// other one has a full parkAfter from the restart before it can park.
			v.Parked, v.seen = sv.Parked, g.clock()
			// honk.go: the horn it had; one from before the horns has none, and is dealt one now.
			if v.Horn = sv.Horn; !knownHorn(v.Horn) {
				v.Horn = g.dealHorn()
			}
		}
		g.vehicles[v.Name] = v
		g.order = append(g.order, v)
		g.priceOpen(v)                  // pricing.go: priced again after a restart
		g.runs.track(v.ID, v.URL, true) // first read spread over one interval
	}
}

func (g *Game) Run(ctx context.Context) {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	g.publish()
	// Tick time (step and publish, lock wait included) is logged every 30 s,
	// so a rehearsal can quote it with and without pollers.
	var n int
	var sum, worst time.Duration
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			start := time.Now()
			g.step()
			g.publish()
			d := time.Since(start)
			n, sum, worst = n+1, sum+d, max(worst, d)
			if time.Since(last) >= 30*time.Second {
				log.Printf("tick: n=%d mean=%s max=%s", n, sum/time.Duration(n), worst)
				n, sum, worst, last = 0, 0, 0, time.Now()
			}
		}
	}
}

// publish builds /state once and keeps the bytes for every poll until the next tick.
func (g *Game) publish() {
	st := g.State()
	b, err := json.Marshal(st)
	if err != nil {
		log.Printf("state: %v", err)
		return
	}
	b = append(b, '\n')
	g.stateLast.Store(&st)
	g.stateJSON.Store(&b)
}

// ServeState answers GET /state from the bytes publish built, without the game lock.
func (g *Game) ServeState(w http.ResponseWriter, r *http.Request) {
	b := g.stateJSON.Load()
	if b == nil {
		g.publish() // before the first tick only
		if b = g.stateJSON.Load(); b == nil {
			http.Error(w, "state not ready", 503)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Add("Vary", "Accept-Encoding") // gzip.go: the same URL answers both ways
	if acceptsGzip(r) {
		gz := g.stateGzipped(b)
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(len(gz)))
		w.Write(gz)
		return
	}
	w.Write(*b)
}

func (g *Game) step() {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()

	for _, v := range g.order {
		if v.To != "" && !now.Before(v.Arrive) {
			v.At, v.To, v.route = v.To, "", nil
			if v.Carrying != nil {
				before := v.Score
				if g.earns(v) { // pricing.go: nothing while over the ceiling
					paid := g.fareFor(v, v.Carrying.Fare) // proof.go: × the factors
					v.Score += paid
					g.tally(v, paid) // rolling.go
				}
				g.logDelivery(v, v.Score-before) // events.go: nothing while off
				v.note(dashEvent{At: now.UTC(), Kind: "delivery", What: fmt.Sprintf("%+d", v.Score-before)})
				v.Deliveries++
				v.Carrying = nil
			}
		}
	}
	if now.Sub(g.lastCharge) >= chargeEvery {
		g.charge() // pricing.go: one minute's running cost
		g.lastCharge = now
	}
	for id, p := range g.passengers {
		if now.After(p.Expires) {
			delete(g.passengers, id)
		}
	}
	g.spawnPassengers(now) // rush.go: the steady target and the rushes

	var views []PassengerView
	for _, p := range g.passengers {
		views = append(views, PassengerView{p.ID, p.From, p.To, p.Fare, p.Expires.Sub(now).Seconds()})
	}
	sort.Slice(views, func(i, j int) bool { return views[i].ID < views[j].ID })
	rivals := map[string]int{}
	for _, v := range g.order {
		if v.To == "" && !v.Parked {
			rivals[v.At]++
		}
	}
	// Ask in a fresh random order every tick. In registration order, whoever
	// joined first would have their request leave first, every time.
	rank, points := g.ownRanks() // dash.go: once for the tick
	turn := append([]*Vehicle(nil), g.order...)
	g.rng.Shuffle(len(turn), func(i, j int) { turn[i], turn[j] = turn[j], turn[i] })
	for _, v := range turn {
		if v.To != "" || v.pending || now.Sub(v.lastAsk) < time.Second {
			continue
		}
		if g.park(v) { // park.go: parked, or parks now; it is not asked
			continue
		}
		url := v.URL
		if v.Class == classHosted {
			if g.hostedURL == "" {
				continue // no hosted-taxi service: the taxi stands still
			}
			url = g.hostedURL + "/t/" + v.ID
		}
		var req MoveReq
		req.You.ID, req.You.Name, req.You.At, req.You.Score = v.ID, v.Name, v.At, v.Score
		req.Passengers, req.RivalsAt = views, rivals
		if v.Class == classHosted {
			st := v.Settings
			req.Settings = &st
			v.askWaiting = len(views) // hostdash.go
		} else {
			req.Dash = g.dashFor(v, rank, points)
		}
		req.TravelS = map[string]float64{}
		for _, l := range landmarks {
			if l.ID != v.At {
				req.TravelS[l.ID] = math.Round(g.travelReal(v.At, l.ID)*10) / 10
			}
		}
		body, _ := json.Marshal(req)
		v.pending, v.lastAsk = true, now
		go g.ask(v, url, body)
	}
}

// ask calls one brain. Answers are applied in the order they arrive, so a
// faster service wins a contested passenger.
func (g *Game) ask(v *Vehicle, url string, body []byte) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), g.timeout)
	defer cancel()
	var mv MoveResp
	ok, status := false, 0
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(url, "/")+"/move", bytes.NewReader(body))
	if err == nil {
		req.Header.Set("Content-Type", "application/json")
		if tok := g.ids.forURL(ctx, url); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		if resp, err := g.client.Do(req); err == nil {
			if status = resp.StatusCode; status == 200 {
				ok = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&mv) == nil
			}
			io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
		}
	}
	ms := float64(time.Since(start).Microseconds()) / 1000
	missed := missedWhy(ctx, ok, status) // events.go

	g.mu.Lock()
	defer g.mu.Unlock()
	defer g.logAnswer(v, url, ms, missed, &mv, v.At) // events.go: nothing while off
	v.pending = false
	v.Asks++
	if v.Class == classHosted { // hostdash.go: what the referee asked, and what came back
		a := hostedAsk{At: start.UTC(), Landmark: v.At, Passengers: v.askWaiting, Ms: round2(ms), Missed: missed}
		if ok {
			a.Answer = mv
		}
		v.noteAsk(a)
	}
	if url == v.URL {
		v.lastAskOK = ok
		if ok && v.readPrivate && !v.proven {
			g.prove(v) // proof.go: the last of the three observations has come in
		}
	}
	if !ok {
		v.Timeouts++
		v.noteMissed(missed, time.Now())
		return
	}
	if !g.countsFor(v, url) {
		// speed.go: the old URL's answer, after a re-point
	} else if v.LatencyMs == 0 {
		v.LatencyMs = ms
	} else {
		v.LatencyMs = 0.8*v.LatencyMs + 0.2*ms
	}
	if v.To != "" {
		return
	}
	switch mv.Action {
	case "pickup":
		if p := g.passengers[mv.Passenger]; p != nil && p.From == v.At {
			delete(g.passengers, p.ID)
			v.Carrying = p
			g.depart(v, p.To)
		}
	case "goto":
		if landmark(mv.Landmark) != nil && mv.Landmark != v.At {
			g.depart(v, mv.Landmark)
		}
	}
}

func (g *Game) depart(v *Vehicle, to string) {
	now := time.Now()
	dur := g.travelReal(v.At, to) // before To is set, so it does not count itself
	v.route = g.route(v.At, to)
	v.To, v.Depart = to, now
	v.Arrive = now.Add(time.Duration(dur * float64(time.Second)))
}

type vehicleState struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// The taxi's class: "hosted" (no URL, driven by the hosted service, not priced)
	// or "own" (its own Cloud Run URL). The big screen ranks the own class and lists
	// the hosted taxis apart; /watch ranks a taxi inside its class.
	Class string `json:"class"`
	// A hosted taxi's strategy (settings.go), for its owner's picker; none for an own taxi.
	Strategy   string  `json:"strategy,omitempty"`
	Lat        float64 `json:"lat"`
	Lng        float64 `json:"lng"`
	Score      int     `json:"score"`
	Deliveries int     `json:"deliveries"`
	Timeouts   int     `json:"timeouts"`
	Asks       int     `json:"asks"`
	LatencyMs  float64 `json:"latency_ms"`
	Carrying   bool    `json:"carrying"`
	To         string  `json:"to,omitempty"`
	// The leg under way (the phone's trip card, watch.js): the passenger's listed fare while it
	// carries one, and the real seconds to arrival and of the whole leg while it drives. All three
	// are absent while it stands, so a room of idle taxis costs /state nothing more.
	Fare    int       `json:"fare,omitempty"`
	EtaS    float64   `json:"eta_s,omitempty"`
	LegS    float64   `json:"leg_s,omitempty"`
	Private bool      `json:"private,omitempty"` // proof.go: proven private now; the lock on the board
	Leaf    bool      `json:"leaf,omitempty"`    // regions.go: the carbon mark, a mark only (10.3)
	Cost    *costView `json:"cost,omitempty"`    // pricing.go: what the taxi pays, its band, and whether it earns (10.4)
	// honk.go: how often the owner has honked; the big screen pulses the taxi when it goes up.
	Honk int `json:"honk,omitempty"`
	// honk.go: a hosted taxi's horn, one of five; the pages play it on a honk.
	Horn string `json:"horn,omitempty"`
	// speed.go: what the answer time multiplies each fare by; only while the rule is on.
	SpeedFactor float64 `json:"speed_factor,omitempty"`
	// rolling.go: the points of the last minutes and the place by them; only while the window is on.
	Window *windowView `json:"window,omitempty"`
	// park.go: a hosted taxi no page has had open for parkAfter. It stays here, so its pages know
	// it; the boards leave it off, and a page that opens it brings it back.
	Parked bool `json:"parked,omitempty"`
}

type State struct {
	Landmarks  []Landmark      `json:"landmarks"`
	Vehicles   []vehicleState  `json:"vehicles"`
	Passengers []PassengerView `json:"passengers"`
	Speedup    float64         `json:"speedup"`
	Routes     string          `json:"routes"`  // google | straight
	Traffic    float64         `json:"traffic"` // mean duration / free-flow duration
	// What a proven-private taxi's fares are multiplied by, for the board's footer.
	PrivateFactor float64 `json:"private_factor"`
	// The speed rule (speed.go), for the board; absent while it is off.
	Speed *speedView `json:"speed,omitempty"`
	// The window the boards rank by, in minutes (rolling.go); absent while it is off.
	WindowMin int `json:"window_min,omitempty"`
	// The rush on now (rush.go); absent when none is.
	Rush *rushView `json:"rush,omitempty"`
	// Where a stop's dot turns orange and red (rush.go), for both pages.
	Busy busyView `json:"busy"`
}

// tenths rounds seconds to a tenth, which is all a progress bar needs, in fewer bytes.
func tenths(s float64) float64 { return math.Round(s*10) / 10 }

func (g *Game) State() State {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	s := State{Landmarks: landmarks, Speedup: g.speedup, Routes: g.source, PrivateFactor: g.privateFactor, Speed: g.speed.view(), WindowMin: int(g.window),
		Vehicles: []vehicleState{}, Passengers: []PassengerView{}, Rush: g.rushViewAt(now),
		Busy: busyLines(g.steadyTarget(), len(landmarks))}
	win := g.windows()
	for _, v := range g.order {
		vs := vehicleState{ID: v.ID, Name: v.Name, Class: classOf(v), Parked: v.Parked, Score: v.Score, Deliveries: v.Deliveries,
			Timeouts: v.Timeouts, Asks: v.Asks, LatencyMs: math.Round(v.LatencyMs), Honk: v.honks,
			Carrying: v.Carrying != nil, To: v.To, Private: v.proven, Leaf: leafOf(v.URL), Cost: g.pricing.view(v.price),
			SpeedFactor: g.speed.shown(v.LatencyMs), Window: win[v.ID]}
		if v.Class == classHosted {
			vs.Strategy, vs.Horn = v.Settings.Strategy, v.Horn
		}
		if v.To == "" {
			l := landmark(v.At)
			// spread parked vehicles a little so a stack stays readable
			h := fnv.New32a()
			h.Write([]byte(v.ID))
			a := float64(h.Sum32()%360) * math.Pi / 180
			vs.Lat, vs.Lng = l.Lat+0.0006*math.Sin(a), l.Lng+0.0009*math.Cos(a)
		} else {
			f := now.Sub(v.Depart).Seconds() / v.Arrive.Sub(v.Depart).Seconds()
			vs.Lat, vs.Lng = v.route.at(f)
			vs.EtaS = tenths(math.Max(0, v.Arrive.Sub(now).Seconds()))
			vs.LegS = tenths(v.Arrive.Sub(v.Depart).Seconds())
		}
		if v.Carrying != nil {
			vs.Fare = v.Carrying.Fare
		}
		s.Vehicles = append(s.Vehicles, vs)
	}
	for _, p := range g.passengers {
		s.Passengers = append(s.Passengers, PassengerView{p.ID, p.From, p.To, p.Fare, p.Expires.Sub(now).Seconds()})
	}
	var d, st float64
	for _, r := range g.routes {
		d += r.Dur
		st += r.Static
	}
	if st > 0 {
		s.Traffic = math.Round(d/st*100) / 100
	}
	return s
}
