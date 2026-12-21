package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// rollingOn is a pricing game (pricing_test.go) with a window of minutes, on a clock the test
// sets: pg.now, which starts on a whole minute.
func rollingOn(t *testing.T, minutes int) *pricingGame {
	pg := newPricingGame(t)
	pg.g.window = rolling(minutes)
	pg.g.clock = func() time.Time { return pg.now }
	return pg
}

// windowOf is a taxi's window in /state: its points and its place.
func windowOf(t *testing.T, g *Game, v *Vehicle) (points, rank int) {
	t.Helper()
	for _, s := range g.State().Vehicles {
		if s.ID == v.ID {
			if s.Window == nil {
				t.Fatalf("%s has no window in /state", v.Name)
			}
			return s.Window.Points, s.Window.Rank
		}
	}
	t.Fatalf("%s is not in /state", v.Name)
	return 0, 0
}

func wantWindow(t *testing.T, g *Game, v *Vehicle, points, rank int) {
	t.Helper()
	if p, r := windowOf(t, g, v); p != points || r != rank {
		t.Errorf("%s: window %d, place %d; want %d, place %d", v.Name, p, r, points, rank)
	}
}

// TestRollingOffIsAsBefore: off is the default, and then a delivery and the running cost change
// the score as ever, nothing is kept, and neither /state nor the snapshot names the window.
func TestRollingOffIsAsBefore(t *testing.T) {
	pg := newPricingGame(t)
	if pg.g.window != 0 {
		t.Fatal("the window is on by default")
	}
	pg.taxi.price = &priceState{PerMin: 30}
	if got := pg.deliver(pg.taxi, 100); got != 100 {
		t.Fatalf("off: a fare of 100 adds %d", got)
	}
	pg.g.charge()
	if pg.taxi.Score != 70 || pg.taxi.boxes != nil {
		t.Fatalf("off: score %d, boxes %v; want 70 and none", pg.taxi.Score, pg.taxi.boxes)
	}
	st, _ := json.Marshal(pg.g.State())
	sn, _ := json.Marshal(pg.g.Snapshot())
	if strings.Contains(string(st), "window") || strings.Contains(string(sn), "boxes") {
		t.Fatalf("off, and the window is named:\n%s\n%s", st, sn)
	}
}

// TestRollingAPointDropsOff: a delivery counts in the minute it was made and the two after it,
// with a window of 3, and the total keeps it.
func TestRollingAPointDropsOff(t *testing.T) {
	pg := rollingOn(t, 3)
	pg.now = pg.now.Add(59 * time.Second) // the last second of a minute: the box is the clock's minute
	pg.deliver(pg.taxi, 100)
	pg.now = pg.now.Add(time.Second)
	pg.deliver(pg.taxi, 40)
	wantWindow(t, pg.g, pg.taxi, 140, 1)
	pg.now = pg.now.Add(time.Minute) // minute 2 of the window's 0, 1, 2
	wantWindow(t, pg.g, pg.taxi, 140, 1)
	pg.now = pg.now.Add(time.Minute) // the 100 was made in minute 0: gone
	wantWindow(t, pg.g, pg.taxi, 40, 1)
	pg.now = pg.now.Add(time.Minute)
	wantWindow(t, pg.g, pg.taxi, 0, 1)
	if pg.taxi.Score != 140 {
		t.Errorf("total %d; want 140", pg.taxi.Score)
	}
}

// TestRollingLateJoiner: a taxi with a tenth of the total leads once the other's old points are
// out of the window, and what each taxi is told of its score is the total.
func TestRollingLateJoiner(t *testing.T) {
	pg := rollingOn(t, 10)
	pg.deliver(pg.taxi, 1000)
	pg.now = pg.now.Add(5 * time.Minute)
	late, err := pg.g.Register("Late", "", "")
	if err != nil {
		t.Fatal(err)
	}
	pg.deliver(late, 100)
	wantWindow(t, pg.g, pg.taxi, 1000, 1)
	wantWindow(t, pg.g, late, 100, 2)
	pg.now = pg.now.Add(5 * time.Minute)
	wantWindow(t, pg.g, late, 100, 1)
	wantWindow(t, pg.g, pg.taxi, 0, 2)
	for _, s := range pg.g.State().Vehicles {
		if want := map[string]int{"Cab": 1000, "Late": 100, "Hosted": 0}[s.Name]; s.Score != want {
			t.Errorf("%s: score %d in /state; want the total, %d", s.Name, s.Score, want)
		}
	}
}

// TestRollingTie: the same window goes by the higher total, then by the name, whoever
// registered first.
func TestRollingTie(t *testing.T) {
	pg := rollingOn(t, 10)
	pg.deliver(pg.hosted, 5)
	pg.now = pg.now.Add(10 * time.Minute)
	a, _ := pg.g.Register("Aaa", "", "")
	for _, v := range []*Vehicle{pg.taxi, pg.hosted, a} {
		pg.deliver(v, 50)
	}
	wantWindow(t, pg.g, pg.hosted, 50, 1) // a total of 55
	wantWindow(t, pg.g, a, 50, 2)         // Aaa before Cab, though Cab registered first
	wantWindow(t, pg.g, pg.taxi, 50, 3)
}

// TestRollingBelowZero: the running cost counts as what it really took. At the floor of zero it
// takes nothing; a taxi that lost more than it won in the window is below zero there, and under
// one that did nothing.
func TestRollingBelowZero(t *testing.T) {
	pg := rollingOn(t, 2)
	pg.taxi.price = &priceState{PerMin: 30}
	pg.g.charge() // a score of 0: nothing to take
	wantWindow(t, pg.g, pg.taxi, 0, 1)
	pg.deliver(pg.taxi, 50)
	pg.g.charge()
	wantWindow(t, pg.g, pg.taxi, 20, 1)
	pg.now = pg.now.Add(2 * time.Minute) // the 50 and the 30 are out
	pg.g.charge()                        // 20 left: 20 is taken, not 30
	if pg.taxi.Score != 0 {
		t.Fatalf("score %d; want the floor", pg.taxi.Score)
	}
	wantWindow(t, pg.g, pg.taxi, -20, 2)
	wantWindow(t, pg.g, pg.hosted, 0, 1)
}

// restarted is a new referee with the same window, restored from what the old one saved, through
// JSON as the stores do, at now.
func restarted(t *testing.T, pg *pricingGame, snap string) *Game {
	t.Helper()
	var s Snapshot
	if err := json.Unmarshal([]byte(snap), &s); err != nil {
		t.Fatal(err)
	}
	g := NewGame(pg.g.routes, "straight", 20, time.Second)
	g.window, g.clock = pg.g.window, pg.g.clock
	g.Restore(s)
	return g
}

// TestRollingSurvivesARestart: the boxes and their minutes come back, and the minutes the referee
// was down have passed.
func TestRollingSurvivesARestart(t *testing.T) {
	pg := rollingOn(t, 10)
	pg.deliver(pg.taxi, 100)
	pg.now = pg.now.Add(4 * time.Minute)
	pg.deliver(pg.taxi, 30)
	snap, _ := json.Marshal(pg.g.Snapshot())

	g := restarted(t, pg, string(snap))
	wantWindow(t, g, g.vehicles["Cab"], 130, 1)
	pg.now = pg.now.Add(6 * time.Minute) // down for 6: the 100 is 10 minutes old
	g = restarted(t, pg, string(snap))
	wantWindow(t, g, g.vehicles["Cab"], 30, 1)
	if n := len(g.vehicles["Cab"].boxes); n != 1 {
		t.Errorf("%d boxes restored; want the 1 inside the window", n)
	}
	if got := g.vehicles["Cab"].Score; got != 130 {
		t.Errorf("total %d after the restart; want 130", got)
	}
}

// TestRollingOldSnapshot: a snapshot from before the boxes restores. Every window starts at 0,
// so the order is the total's until points come in.
func TestRollingOldSnapshot(t *testing.T) {
	pg := rollingOn(t, 10)
	old := fmt.Sprintf(`{"saved":"2026-12-05T08:59:00Z","next_v":2,"next_p":7,"vehicles":[
		{"id":"v1","name":"Low","url":"https://a.example","token":"x","at":%q,"score":10,"deliveries":1,"timeouts":0,"asks":9,"latency_ms":40},
		{"id":"v2","name":"High","url":"https://b.example","token":"y","at":%q,"score":900,"deliveries":9,"timeouts":0,"asks":9,"latency_ms":40}]}`,
		landmarks[0].ID, landmarks[1].ID)
	g := restarted(t, pg, old)
	wantWindow(t, g, g.vehicles["High"], 0, 1)
	wantWindow(t, g, g.vehicles["Low"], 0, 2)
	if g.vehicles["High"].Score != 900 || g.vehicles["Low"].Score != 10 {
		t.Errorf("scores %d and %d; want 900 and 10", g.vehicles["High"].Score, g.vehicles["Low"].Score)
	}
}

// TestRollingFitsTheSnapshot: at most one box a minute is kept, however long the game, and 200
// taxis with the longest window stay under Firestore's 1 MiB a document.
func TestRollingFitsTheSnapshot(t *testing.T) {
	pg := rollingOn(t, maxWindow)
	for i := 0; i < 3*maxWindow; i++ {
		pg.g.tally(pg.taxi, 100)
		pg.g.tally(pg.taxi, -25)
		pg.now = pg.now.Add(time.Minute)
	}
	if n := len(pg.taxi.boxes); n != maxWindow {
		t.Fatalf("%d boxes kept; want %d", n, maxWindow)
	}
	pg.now = pg.now.Add(-time.Minute) // still in the last box's minute: all boxes are inside
	s := pg.g.Snapshot()
	var one SnapVehicle
	for _, sv := range s.Vehicles {
		if sv.Name == "Cab" {
			one = sv
		}
	}
	s.Vehicles = nil
	for i := 0; i < 200; i++ {
		s.Vehicles = append(s.Vehicles, one)
	}
	b, _ := json.Marshal(s)
	if len(one.Boxes) != maxWindow || len(b) >= 1<<20 {
		t.Errorf("200 taxis with %d boxes each: %d bytes; want under %d", len(one.Boxes), len(b), 1<<20)
	}
	t.Logf("200 taxis × %d boxes: %d bytes", len(one.Boxes), len(b))
}

// TestRollingInState: on, /state carries the window's length, and each taxi's points, a 0 too.
func TestRollingInState(t *testing.T) {
	pg := rollingOn(t, 30)
	pg.deliver(pg.taxi, 12)
	b, _ := json.Marshal(pg.g.State())
	for _, want := range []string{`"window_min":30`, `"window":{"points":12,"rank":1}`, `"window":{"points":0,"rank":2}`, `"score":12`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("/state lacks %s: %s", want, b)
		}
	}
}

// TestRollingCheck: lengths the referee refuses to start on.
func TestRollingCheck(t *testing.T) {
	for _, r := range []rolling{0, 1, 30, 60, maxWindow} {
		if err := r.check(); err != nil {
			t.Errorf("refused: %v", err)
		}
	}
	for _, r := range []rolling{-1, maxWindow + 1} {
		if r.check() == nil {
			t.Errorf("taken: %d", int(r))
		}
	}
}

// TestDeployTakesTheWindow: WINDOW reaches the referee's env and the head lines; without it the
// commands are the ones printed before.
func TestDeployTakesTheWindow(t *testing.T) {
	dry := func(env ...string) (string, error) {
		out, err, _ := runScript(t, "deploy-referee.sh", append(env, projectEnv...), "--dry-run")
		return out, err
	}
	cmds := func(out string) string {
		var l []string
		for _, s := range strings.Split(out, "\n") {
			if strings.HasPrefix(s, "+ ") {
				l = append(l, s)
			}
		}
		return strings.Join(l, "\n")
	}
	off, err := dry()
	if err != nil || strings.Contains(off, "RUSH_WINDOW") || !strings.Contains(off, "window:  off") {
		t.Fatalf("without WINDOW: %v\n%s", err, off)
	}
	on, err := dry("WINDOW=45")
	if err != nil || !strings.Contains(on, "window:  on: the boards rank the points of the last 45 minutes") {
		t.Fatalf("WINDOW=45: %v\n%s", err, on)
	}
	if !strings.Contains(cmds(on), ",RUSH_WINDOW=45") || strings.Replace(cmds(on), ",RUSH_WINDOW=45", "", 1) != cmds(off) {
		t.Errorf("WINDOW=45 changes more than RUSH_WINDOW=45:\n%s", on)
	}
	if zero, err := dry("WINDOW=0"); err != nil || cmds(zero) != cmds(off) {
		t.Errorf("WINDOW=0 is not off: %v\n%s", err, zero)
	}
	for _, bad := range []string{"30m", "-5", "1.5", "30,RUSH_GAME=x", "121", "030"} {
		if out, err := dry("WINDOW=" + bad); err == nil {
			t.Errorf("WINDOW=%s was taken:\n%s", bad, out)
		}
	}
}
