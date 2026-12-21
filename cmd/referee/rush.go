package main

import (
	"fmt"
	"math"
	"time"
)

// Rushes: now and then one stop gets a burst of extra passengers, so the game has moments of
// drama. They are controlled random: the size and the gap are
// random within bounds, and the game cools down when rushes stack and passengers overflow.
//
// The bounds are tuned for 100 taxis on the streets and scale with that number, so a load run
// can move them here without touching the logic below. Belgrade has 15 stops, and the steady
// target (passengerShare × taxis) puts a share of about 4.7 at each stop at 100 taxis, 11.7 at
// 250: ink on the boards.
const (
	// A burst at 100 taxis is 8 to 12 passengers, uniform. That lifts one stop from about 5
	// to 13 to 17 waiting: red on the boards (10 at 100 taxis, busyLines), plain to the room.
	// The size scales linearly with taxis, so a burst is always about 2 shares above the red line
	// at 250 too (12 + 20 to 30, red at 24).
	rushBurstMinAt100 = 8
	rushBurstMaxAt100 = 12
	// Never fewer than 4, so a rush in a small game still turns its stop orange (6+, the floor); never
	// more than 30, so one stop cannot hold a quarter of a large game's passengers.
	rushBurstFloor = 4
	rushBurstCeil  = 30
	// The burst arrives over a few seconds, not in one tick, so the dot visibly swells.
	rushArrive = 4 * time.Second
	// A rush is on, for the banner and for the target, this long after it starts. Rush
	// passengers still expire like any other (60 to 120 s); this only bounds how long they
	// sit on top of the steady target.
	rushLasts = 45 * time.Second
	// The gap from one rush's end to the next rush's start: 2 to 4 minutes at 100 taxis,
	// uniform. It is the cooldown. It is scaled by sqrt(100/taxis) within rushGapScaleMin and
	// rushGapScaleMax: a small game takes longer to clear a burst, so it waits longer (×1.5 at
	// 44 taxis or fewer); a large one waits less, but not under 0.7 × (1.4 to 2.8 min at 250).
	rushGapMin      = 2 * time.Minute
	rushGapMax      = 4 * time.Minute
	rushGapScaleMin = 0.7
	rushGapScaleMax = 1.5
	// The first rush waits one gap from the moment rushes are first considered.
	// No rush with fewer taxis than this on the streets: nobody to serve it.
	rushMinTaxis = 3

	// A busy stop (busyLines), relative to a stop's share: a stop's dot is orange at busyOrangeShare × the share a stop has of the steady
	// target, and red at busyRedShare ×. No new rush starts while any stop is red, which is what
	// keeps it controlled. The floors keep a small game from going red at 2 waiting (the
	// target's minimum of 6 is 0.4 a stop): below about 75 taxis the lines are 6 and 10:
	// up to 5 black, 6 to 9 orange, 10 or more red.
	busyOrangeShare = 1.5
	busyRedShare    = 2.0
	busyOrangeFloor = 6
	busyRedFloor    = 10

	// The steady target: this share of the taxis on the streets, and never fewer than
	// passengerFloor (park.go: a parked taxi takes no passenger). At most passengerPerTick
	// are added a tick.
	passengerShare   = 0.7
	passengerFloor   = 6
	passengerPerTick = 3
)

// rushState is the rush on now, or the last one until the next starts.
type rushState struct {
	Stop       string
	Start, End time.Time
	size, sent int
}

// busyView is where a stop turns orange and red, in /state, so both pages draw by the same lines.
type busyView struct {
	Share    float64 `json:"share"`     // the steady target over the stops
	OrangeAt int     `json:"orange_at"` // orange at this many waiting or more
	RedAt    int     `json:"red_at"`    // red at this many waiting or more
}

// busyLines are the orange and red lines for a steady target over n stops.
func busyLines(target, n int) busyView {
	share := float64(target) / float64(max(n, 1))
	return busyView{Share: math.Round(share*100) / 100,
		OrangeAt: max(busyOrangeFloor, int(math.Ceil(busyOrangeShare*share-1e-9))),
		RedAt:    max(busyRedFloor, int(math.Ceil(busyRedShare*share-1e-9)))}
}

// rushView is the active rush in /state, so the pages can show it.
type rushView struct {
	Stop    string    `json:"stop"`
	Name    string    `json:"name"`
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	EndsInS float64   `json:"ends_in_s"`
}

// steadyTarget is the number waiting the game keeps, with no rush.
func (g *Game) steadyTarget() int {
	return max(int(passengerShare*float64(g.onStreets())), passengerFloor)
}

// rushBurst draws a burst size for n taxis on the streets.
func (g *Game) rushBurst(n int) int {
	lo := float64(rushBurstMinAt100) * float64(n) / 100
	hi := float64(rushBurstMaxAt100) * float64(n) / 100
	size := int(math.Round(lo + g.rng.Float64()*(hi-lo)))
	return min(max(size, rushBurstFloor), rushBurstCeil)
}

// rushGap draws the gap before the next rush for n taxis on the streets.
func (g *Game) rushGap(n int) time.Duration {
	scale := rushGapScaleMax
	if n > 0 {
		scale = min(max(math.Sqrt(100/float64(n)), rushGapScaleMin), rushGapScaleMax)
	}
	d := rushGapMin + time.Duration(g.rng.Int63n(int64(rushGapMax-rushGapMin)+1))
	return time.Duration(float64(d) * scale)
}

// rushOn is the active rush at now, or nil.
func (g *Game) rushOn(now time.Time) *rushState {
	if g.rush != nil && now.Before(g.rush.End) {
		return g.rush
	}
	return nil
}

// rushBlocked says why no rush may start now, or "" when one may.
func (g *Game) rushBlocked(now time.Time, target int) string {
	if g.rushOn(now) != nil {
		return "a rush is on"
	}
	if now.Before(g.nextRush) {
		return "cooldown"
	}
	if g.onStreets() < rushMinTaxis {
		return "too few taxis"
	}
	if len(g.passengers) > target {
		return "over the target"
	}
	red := busyLines(target, len(landmarks)).RedAt
	at := map[string]int{}
	for _, p := range g.passengers {
		if at[p.From]++; at[p.From] >= red {
			return "a stop is red"
		}
	}
	return ""
}

// spawnPassengers keeps the steady target and runs the rushes, at now.
func (g *Game) spawnPassengers(now time.Time) {
	target := g.steadyTarget()
	n := g.onStreets()
	if g.nextRush.IsZero() {
		g.nextRush = now.Add(g.rushGap(n))
	}
	if g.rushBlocked(now, target) == "" {
		a := g.rng.Intn(len(landmarks))
		g.rush = &rushState{Stop: landmarks[a].ID, Start: now, End: now.Add(rushLasts), size: g.rushBurst(n)}
		g.nextRush = g.rush.End.Add(g.rushGap(n))
	}

	// The steady target counts every passenger, except during a rush, when the rush's own
	// come on top. Once the rush ends they count again, so the steady spawner waits for them
	// to be taken or expire: the target is never raised.
	r := g.rushOn(now)
	steady := 0
	for _, p := range g.passengers {
		if r == nil || p.rush != r {
			steady++
		}
	}
	for i := 0; i < passengerPerTick && steady < target; i++ {
		a := g.rng.Intn(len(landmarks))
		g.addPassenger(now, landmarks[a].ID, nil)
		steady++
	}

	if r != nil && r.sent < r.size {
		due := r.size
		if f := now.Sub(r.Start).Seconds() / rushArrive.Seconds(); f < 1 {
			due = max(1, int(math.Ceil(f*float64(r.size))))
		}
		for ; r.sent < due; r.sent++ {
			g.addPassenger(now, r.Stop, r)
		}
	}
}

// addPassenger adds one passenger at from, to a random other stop, expiring in 60 to 120 s.
func (g *Game) addPassenger(now time.Time, from string, r *rushState) {
	a := 0
	for i, l := range landmarks {
		if l.ID == from {
			a = i
		}
	}
	b := (a + 1 + g.rng.Intn(len(landmarks)-1)) % len(landmarks)
	to := landmarks[b].ID
	fare := 5
	if rt := g.route(from, to); rt != nil {
		fare = max(int(rt.Dur/10), 5)
	}
	g.nextP++
	id := fmt.Sprintf("p%d", g.nextP)
	g.passengers[id] = &Passenger{ID: id, From: from, To: to, Fare: fare,
		Expires: now.Add(time.Duration(60+g.rng.Intn(60)) * time.Second), rush: r}
}

// rushView is the rush on at now, for /state, or nil.
func (g *Game) rushViewAt(now time.Time) *rushView {
	r := g.rushOn(now)
	if r == nil {
		return nil
	}
	name := r.Stop
	if l := landmark(r.Stop); l != nil {
		name = l.Name
	}
	return &rushView{Stop: r.Stop, Name: name, Start: r.Start.UTC(), End: r.End.UTC(),
		EndsInS: math.Round(r.End.Sub(now).Seconds()*10) / 10}
}
