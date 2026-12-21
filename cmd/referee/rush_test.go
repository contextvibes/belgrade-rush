package main

import (
	"encoding/json"
	"fmt"
	"math"
	mrand "math/rand"
	"testing"
	"time"
)

// rushGame is a game with n taxis on the streets, a fixed rng and a fake clock.
type rushGame struct {
	g   *Game
	now time.Time
}

func newRushGame(t *testing.T, n int) *rushGame {
	t.Helper()
	g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	g.rng = mrand.New(mrand.NewSource(7))
	for i := 0; i < n; i++ {
		v := &Vehicle{ID: fmt.Sprintf("v%d", i), Name: fmt.Sprintf("T%d", i), At: landmarks[0].ID}
		g.vehicles[v.ID] = v
		g.order = append(g.order, v)
	}
	rg := &rushGame{g: g, now: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)}
	g.clock = func() time.Time { return rg.now }
	return rg
}

// tick advances the fake clock one game tick, expires and spawns as step does.
func (rg *rushGame) tick() {
	rg.now = rg.now.Add(250 * time.Millisecond)
	for id, p := range rg.g.passengers {
		if rg.now.After(p.Expires) {
			delete(rg.g.passengers, id)
		}
	}
	rg.g.spawnPassengers(rg.now)
}

func (rg *rushGame) run(d time.Duration) {
	for end := rg.now.Add(d); rg.now.Before(end); {
		rg.tick()
	}
}

func (rg *rushGame) rushCount() (n int) {
	for _, p := range rg.g.passengers {
		if p.rush != nil {
			n++
		}
	}
	return n
}

// takeRush removes every rush passenger, as taxis picking them up would.
func (rg *rushGame) takeRush() {
	for id, p := range rg.g.passengers {
		if p.rush != nil {
			delete(rg.g.passengers, id)
		}
	}
}

// Without a rush the number waiting is the steady target and never more: 0.7 × taxis, min 6.
func TestRushSteadyStateUnchanged(t *testing.T) {
	for _, n := range []int{0, 5, 100, 250} {
		rg := newRushGame(t, n)
		rg.g.nextRush = rg.now.Add(24 * time.Hour)
		want := max(int(0.7*float64(n)), 6)
		for i := 0; i < 4*300; i++ { // five minutes
			rg.tick()
			if got := len(rg.g.passengers); got > want {
				t.Fatalf("%d taxis: %d waiting, over the target %d", n, got, want)
			}
		}
		if got := len(rg.g.passengers); got != want {
			t.Errorf("%d taxis: %d waiting after five minutes, want %d", n, got, want)
		}
		if rg.g.rush != nil {
			t.Errorf("%d taxis: a rush started before it was due", n)
		}
	}
}

// A rush comes on top of the target while it is on, and does not raise the target after.
func TestRushOnTopOnlyWhileOn(t *testing.T) {
	rg := newRushGame(t, 100)
	rg.g.nextRush = rg.now.Add(24 * time.Hour)
	rg.run(time.Minute)
	rg.g.nextRush = rg.now // due now
	rg.run(rushArrive + time.Second)
	r := rg.g.rush
	if r == nil {
		t.Fatal("no rush started when one was due")
	}
	if r.size < 8 || r.size > 12 {
		t.Errorf("burst at 100 taxis is %d, want 8 to 12", r.size)
	}
	if got, want := len(rg.g.passengers), 70+rg.rushCount(); got != want {
		t.Errorf("during the rush %d waiting, want the target 70 + %d rush", got, rg.rushCount())
	}
	if rg.rushCount() != r.size {
		t.Errorf("%d rush passengers, want the whole burst %d", rg.rushCount(), r.size)
	}
	rg.run(rushLasts) // the rush ends; its passengers have not expired yet
	if rg.g.rushOn(rg.now) != nil {
		t.Fatal("the rush is still on after rushLasts")
	}
	// Taxis take 10 ordinary passengers. The rush's leftovers now count toward the target, so the
	// steady spawner refills only up to it: the total never goes over max(70, what is left).
	k, took := rg.rushCount(), 0
	for id, p := range rg.g.passengers {
		if p.rush == nil && took < 10 {
			delete(rg.g.passengers, id)
			took++
		}
	}
	rg.run(2 * time.Second)
	if got, ceil := len(rg.g.passengers), max(70, 60+k); rg.rushCount() == k && got > ceil {
		t.Fatalf("after the rush, with %d rush passengers left, %d waiting: over %d, the target was raised", k, got, ceil)
	}
	for i := 0; i < 4*120; i++ { // until every rush passenger has expired
		rg.tick()
		if got := len(rg.g.passengers); got > 70 && rg.rushCount() == 0 {
			t.Fatalf("after the rush %d waiting with no rush passenger left, over 70", got)
		}
	}
	if rg.rushCount() != 0 || len(rg.g.passengers) != 70 {
		t.Errorf("after the rush drained: %d waiting (%d rush), want 70 (0)", len(rg.g.passengers), rg.rushCount())
	}
}

// Only one rush at a time: while one is on, a due time does not start another.
func TestRushOneAtATime(t *testing.T) {
	rg := newRushGame(t, 100)
	rg.g.nextRush = rg.now
	rg.tick()
	first := rg.g.rush
	if first == nil {
		t.Fatal("no rush started when one was due")
	}
	for rg.now.Before(first.End.Add(-250 * time.Millisecond)) {
		rg.g.nextRush = rg.now // forced due every tick
		rg.tick()
		if rg.g.rush != first {
			t.Fatalf("a second rush started at %s while the first was on", rg.now)
		}
	}
	if got := rg.g.rushBlocked(first.Start.Add(time.Second), 70); got != "a rush is on" {
		t.Errorf("blocked = %q during a rush, want %q", got, "a rush is on")
	}
}

// After a rush, the next waits out a random gap (the cooldown) and starts when it is over.
func TestRushCooldown(t *testing.T) {
	for _, n := range []int{20, 60, 100, 250} {
		rg := newRushGame(t, n)
		rg.g.nextRush = rg.now
		rg.tick()
		first := rg.g.rush
		if first == nil {
			t.Fatalf("%d taxis: no rush started when one was due", n)
		}
		scale := min(max(math.Sqrt(100/float64(n)), rushGapScaleMin), rushGapScaleMax)
		gap := rg.g.nextRush.Sub(first.End)
		lo, hi := time.Duration(float64(rushGapMin)*scale), time.Duration(float64(rushGapMax)*scale)
		if gap < lo || gap > hi {
			t.Errorf("%d taxis: gap %s, want %s to %s", n, gap, lo, hi)
		}
		due := rg.g.nextRush
		for rg.now.Add(250 * time.Millisecond).Before(due) { // the next tick is still inside the cooldown
			rg.tick()
			rg.takeRush() // taxis keep up: nothing blocks but the cooldown
			if rg.g.rush != first {
				t.Fatalf("%d taxis: a rush started %s before the cooldown ended", n, due.Sub(rg.now))
			}
		}
		rg.tick()
		if rg.g.rush == first {
			t.Errorf("%d taxis: no rush once the cooldown ended (blocked: %q)", n, rg.g.rushBlocked(rg.now, rg.g.steadyTarget()))
		}
	}
}

// Overloaded, no rush starts: above the target, or any stop red. It starts once that drains.
func TestRushSuppressedWhenOverloaded(t *testing.T) {
	rg := newRushGame(t, 100)
	rg.g.nextRush = rg.now.Add(24 * time.Hour)
	rg.run(time.Minute)

	// Over the target: a pile-up the taxis cannot clear.
	for i := 0; i < 5; i++ {
		rg.g.addPassenger(rg.now, landmarks[i].ID, nil)
	}
	rg.g.nextRush = rg.now
	rg.tick()
	if rg.g.rush != nil {
		t.Fatal("a rush started with more waiting than the target")
	}
	if got := rg.g.rushBlocked(rg.now, 70); got != "over the target" {
		t.Errorf("blocked = %q, want %q", got, "over the target")
	}

	// Below the target, but one stop red.
	for id := range rg.g.passengers {
		delete(rg.g.passengers, id)
	}
	for i := 0; i < busyLines(70, len(landmarks)).RedAt; i++ {
		rg.g.addPassenger(rg.now, landmarks[0].ID, nil)
	}
	if got := rg.g.rushBlocked(rg.now, 70); got != "a stop is red" {
		t.Fatalf("blocked = %q, want %q", got, "a stop is red")
	}
	rg.g.spawnPassengers(rg.now)
	if rg.g.rush != nil {
		t.Fatal("a rush started while a stop was red")
	}

	// It drains: the red stop is served, and the waiting falls back to the target.
	for id, p := range rg.g.passengers {
		if p.From == landmarks[0].ID {
			delete(rg.g.passengers, id)
		}
	}
	for i := 0; i < 4*60 && rg.g.rush == nil; i++ {
		rg.tick()
	}
	if rg.g.rush == nil {
		t.Errorf("no rush after the overload drained (blocked: %q)", rg.g.rushBlocked(rg.now, 70))
	}
}

// Too few taxis on the streets: no rush.
func TestRushNeedsTaxis(t *testing.T) {
	rg := newRushGame(t, rushMinTaxis-1)
	rg.g.nextRush = rg.now
	rg.run(time.Minute)
	if rg.g.rush != nil {
		t.Error("a rush started with too few taxis to serve it")
	}
}

// The burst and gap stay inside their bounds at every size of game.
func TestRushBounds(t *testing.T) {
	g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	g.rng = mrand.New(mrand.NewSource(1))
	for _, n := range []int{1, 10, 50, 100, 250, 1000} {
		for i := 0; i < 200; i++ {
			if b := g.rushBurst(n); b < rushBurstFloor || b > rushBurstCeil {
				t.Fatalf("%d taxis: burst %d outside %d to %d", n, b, rushBurstFloor, rushBurstCeil)
			}
			gap := g.rushGap(n)
			if gap < time.Duration(float64(rushGapMin)*rushGapScaleMin) || gap > time.Duration(float64(rushGapMax)*rushGapScaleMax) {
				t.Fatalf("%d taxis: gap %s out of bounds", n, gap)
			}
		}
	}
}

// /state carries the rush on now, with its stop, start and end, and none when none is on.
func TestRushInState(t *testing.T) {
	rg := newRushGame(t, 100)
	if s := rg.g.State(); s.Rush != nil {
		t.Fatalf("rush in /state before any: %+v", s.Rush)
	}
	start := time.Now()
	rg.g.rush = &rushState{Stop: landmarks[2].ID, Start: start, End: start.Add(rushLasts), size: 10}
	b, err := json.Marshal(rg.g.State())
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Rush *rushView `json:"rush"`
		Busy busyView  `json:"busy"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Rush == nil || got.Rush.Stop != landmarks[2].ID || got.Rush.Name != landmarks[2].Name ||
		!got.Rush.End.Equal(start.Add(rushLasts).UTC().Round(0)) || got.Rush.EndsInS <= 0 {
		t.Errorf("rush in /state = %+v", got.Rush)
	}
	if got.Busy.OrangeAt != 7 || got.Busy.RedAt != 10 || got.Busy.Share != 4.67 {
		t.Errorf("busy in /state at 100 taxis = %+v, want share 4.67, orange 7, red 10", got.Busy)
	}
	rg.g.rush.End = time.Now().Add(-time.Second)
	if s := rg.g.State(); s.Rush != nil {
		t.Errorf("an ended rush still in /state: %+v", s.Rush)
	}
}

// The orange and red lines follow a stop's share of the steady target, with floors for a small game.
func TestBusyLines(t *testing.T) {
	for _, c := range []struct{ taxis, orange, red int }{
		{0, 6, 10}, {20, 6, 10}, {75, 6, 10}, {100, 7, 10}, {120, 9, 12}, {250, 18, 24},
	} {
		rg := newRushGame(t, c.taxis)
		got := busyLines(rg.g.steadyTarget(), len(landmarks))
		if got.OrangeAt != c.orange || got.RedAt != c.red {
			t.Errorf("%d taxis: orange %d, red %d; want %d, %d (share %.2f)", c.taxis, got.OrangeAt, got.RedAt, c.orange, c.red, got.Share)
		}
	}
}

// At 250 taxis the share is 11.7 a stop: the steady state keeps no stop red, so rushes fire.
func TestRushFiresAt250(t *testing.T) {
	rg := newRushGame(t, 250)
	rg.g.nextRush = rg.now.Add(24 * time.Hour)
	rg.run(2 * time.Minute)
	rg.g.nextRush = rg.now
	rg.run(time.Second)
	if rg.g.rush == nil {
		t.Fatalf("no rush at 250 taxis (blocked: %q)", rg.g.rushBlocked(rg.now, rg.g.steadyTarget()))
	}
	if b := rg.g.rush.size; b < 20 || b > 30 {
		t.Errorf("burst at 250 taxis is %d, want 20 to 30", b)
	}
}
