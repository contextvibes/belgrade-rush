package main

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// speedOn is a pricing game (pricing_test.go) with the rule on, at its default numbers.
func speedOn(t *testing.T) *pricingGame {
	pg := newPricingGame(t)
	pg.g.speed.On = true
	return pg
}

// TestSpeedOffIsAsBefore: off is the default, and then the answer time changes no fare, with
// and without the private factor, and /state names the rule nowhere.
func TestSpeedOffIsAsBefore(t *testing.T) {
	pg := newPricingGame(t)
	if pg.g.speed.On || defaultSpeed().On {
		t.Fatal("the rule is on by default")
	}
	for _, ms := range []float64{0, 40, 200, 500, 800, 3000} {
		pg.taxi.LatencyMs = ms
		for fare := 5; fare <= 200; fare++ {
			pg.taxi.proven = false
			if got := pg.g.fareFor(pg.taxi, fare); got != fare {
				t.Fatalf("off, %g ms: a fare of %d pays %d", ms, fare, got)
			}
			pg.taxi.proven = true
			if got, want := pg.g.fareFor(pg.taxi, fare), int(math.Round(float64(fare)*defaultPrivateFactor)); got != want {
				t.Fatalf("off, proven, %g ms: a fare of %d pays %d; want %d", ms, fare, got, want)
			}
		}
	}
	if b, _ := json.Marshal(pg.g.State()); strings.Contains(string(b), `"speed"`) || strings.Contains(string(b), "speed_factor") {
		t.Fatalf("off, and /state names the rule: %s", b)
	}
}

// TestSpeedOnAFare: what a delivery adds, through step, at four answer times and
// with none yet; with the private factor, rounded once; never below the floor.
func TestSpeedOnAFare(t *testing.T) {
	pg := speedOn(t)
	cases := []struct {
		ms, factor    float64
		fare, private int // what a fare of 100 pays, and the same proven private
	}{
		{0, 1, 100, 150}, // no answer time yet
		{40, 1.06, 106, 159},
		{200, 0.9, 90, 135},
		{500, 0.6, 60, 90},
		{800, 0.3, 30, 45},
		{3000, speedFloor, 30, 45}, // the floor: the formula says -1.9
	}
	for _, c := range cases {
		pg.taxi.LatencyMs = c.ms
		if got := pg.g.speed.factor(c.ms); !near(got, c.factor) {
			t.Errorf("%g ms: factor %g; want %g", c.ms, got, c.factor)
		}
		pg.taxi.proven = false
		a := pg.deliver(pg.taxi, 100)
		pg.taxi.proven = true
		b := pg.deliver(pg.taxi, 100)
		if a != c.fare || b != c.private {
			t.Errorf("%g ms: a fare of 100 adds %d, private %d; want %d and %d", c.ms, a, b, c.fare, c.private)
		}
		t.Logf("%4g ms: ×%.2f, a fare of 100 adds %d, private %d", c.ms, pg.g.speed.factor(c.ms), a, b)
	}
	// Rounded once: 11 × 0.6 × 1.5 = 9.9 → 10. Twice would give 6.6 → 7, × 1.5 = 10.5 → 11.
	pg.taxi.LatencyMs = 500
	if got := pg.deliver(pg.taxi, 11); got != 10 {
		t.Errorf("11 × 0.6 × 1.5 adds %d; want 10, rounded once", got)
	}
}

// TestSpeedOverTheCeiling: over the ceiling a fare adds nothing, however fast the answer.
func TestSpeedOverTheCeiling(t *testing.T) {
	pg := speedOn(t)
	pg.taxi.LatencyMs, pg.taxi.price = 40, &priceState{Over: true}
	if got := pg.deliver(pg.taxi, 100); got != 0 {
		t.Fatalf("over the ceiling a fare of 100 adds %d; want 0", got)
	}
}

// TestSpeedHosted: the same rule for a hosted taxi.
func TestSpeedHosted(t *testing.T) {
	g := speedOn(t).g
	v, err := g.Register("Hosted Two", "", "")
	if err != nil {
		t.Fatal(err)
	}
	v.LatencyMs = 500
	if got := g.fareFor(v, 100); got != 60 {
		t.Fatalf("hosted, 500 ms: a fare of 100 pays %d; want 60", got)
	}
}

// TestSpeedRepoint: on, a re-point to another URL starts the answer time again, the same URL
// keeps it, and the old URL's late answer is not counted. Off, it is kept as before.
func TestSpeedRepoint(t *testing.T) {
	for _, on := range []bool{true, false} {
		g := newPricingGame(t).g
		g.speed.On = on
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(20 * time.Millisecond)
			w.Write([]byte(`{"action":"wait"}`))
		}))
		defer srv.Close()
		g.client = srv.Client()
		v, err := g.Register("Mover", srv.URL+"/old", "")
		if err != nil {
			t.Fatal(err)
		}
		v.LatencyMs = 700
		g.Register("Mover", srv.URL+"/old", v.Token)
		if v.LatencyMs != 700 {
			t.Fatalf("on=%v: the same URL again changed the answer time to %g", on, v.LatencyMs)
		}
		g.Register("Mover", srv.URL+"/new", v.Token)
		if want := map[bool]float64{true: 0, false: 700}[on]; v.LatencyMs != want {
			t.Fatalf("on=%v: after a re-point the answer time is %g; want %g", on, v.LatencyMs, want)
		}
		g.ask(v, srv.URL+"/old", []byte(`{}`)) // asked before the re-point, answered after it
		if late := v.LatencyMs != 0 && v.LatencyMs != 700; late == on {
			t.Fatalf("on=%v: the old URL's late answer left %g", on, v.LatencyMs)
		}
		g.ask(v, srv.URL+"/new", []byte(`{}`))
		if v.LatencyMs < 20 {
			t.Fatalf("on=%v: the new URL's answer was not counted: %g ms", on, v.LatencyMs)
		}
	}
}

// TestSpeedInState: on, /state carries the rule and each taxi's factor to two decimals.
func TestSpeedInState(t *testing.T) {
	pg := speedOn(t)
	pg.taxi.LatencyMs = 123
	b, _ := json.Marshal(pg.g.State())
	for _, want := range []string{`"speed":{"base":1.1,"slope":1,"floor":0.3}`, `"latency_ms":123`, `"speed_factor":0.98`, `"speed_factor":1}`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("/state lacks %s: %s", want, b)
		}
	}
}

// TestSpeedCheck: numbers the referee refuses to start on.
func TestSpeedCheck(t *testing.T) {
	if err := defaultSpeed().check(); err != nil {
		t.Fatalf("the defaults are refused: %v", err)
	}
	for _, s := range []speedRule{{Base: 0.2}, {Base: 1, Slope: -1}, {Base: math.NaN()}, {Base: 1, Slope: math.NaN()}, {Base: math.Inf(1)}, {Base: 1, Slope: math.Inf(1)}} {
		if s.check() == nil {
			t.Errorf("taken: %+v", s)
		}
	}
}

// TestDeployTakesTheSpeedSwitch: SPEED=1 reaches the referee's env and the head lines; without
// it the commands are the ones printed today.
func TestDeployTakesTheSpeedSwitch(t *testing.T) {
	dry := func(env ...string) (string, error) {
		out, err, _ := runScript(t, "deploy-referee.sh", append(env, projectEnv...), "--dry-run")
		return out, err
	}
	off, err := dry()
	if err != nil || strings.Contains(off, "RUSH_SPEED") || !strings.Contains(off, "speed:   off") {
		t.Fatalf("without SPEED: %v\n%s", err, off)
	}
	on, err := dry("SPEED=1")
	if err != nil || !strings.Contains(on, "speed:   on: each fare × (1.1 - 1.0 × answer time in seconds)") {
		t.Fatalf("SPEED=1: %v\n%s", err, on)
	}
	// The env value is the only difference in what is run.
	cmds := func(out string) string {
		var l []string
		for _, s := range strings.Split(out, "\n") {
			if strings.HasPrefix(s, "+ ") {
				l = append(l, s)
			}
		}
		return strings.Join(l, "\n")
	}
	if !strings.Contains(cmds(on), ",RUSH_SPEED=1") || strings.Replace(cmds(on), ",RUSH_SPEED=1", "", 1) != cmds(off) {
		t.Errorf("SPEED=1 changes more than RUSH_SPEED=1:\n%s", on)
	}
	if out, err := dry("SPEED=1", "SPEED_BASE=1.2", "SPEED_SLOPE=0.5"); err != nil || !strings.Contains(out, ",RUSH_SPEED=1,RUSH_SPEED_BASE=1.2,RUSH_SPEED_SLOPE=0.5") {
		t.Errorf("the numbers do not reach the env: %v\n%s", err, out)
	}
	for _, bad := range [][]string{{"SPEED=yes"}, {"SPEED=1", "SPEED_BASE=fast"}, {"SPEED=1", "SPEED_SLOPE=1,2"}, {"SPEED_BASE=1.2"}} {
		if out, err := dry(bad...); err == nil {
			t.Errorf("%v was taken:\n%s", bad, out)
		}
	}
}
