package main

import (
	"encoding/json"
	"testing"
	"time"
)

// The phone's trip card (watch.js) reads the leg from /state: a moving taxi carries eta_s and leg_s,
// a carrying one its passenger's fare, and a standing one none of the three.
func TestStateCarriesTheLeg(t *testing.T) {
	routes, _ := loadRoutes("", t.TempDir()+"/routes.json", time.Hour)
	g := NewGame(routes, "straight", 20, time.Second)
	if _, err := g.Register("Ana", "https://a.example", ""); err != nil {
		t.Fatal(err)
	}
	v := g.order[0]
	from, to := landmarks[0].ID, landmarks[1].ID
	v.At = from

	// Standing: no leg, no fare, and none of the three keys on the wire.
	raw, _ := json.Marshal(g.State().Vehicles[0])
	var m map[string]any
	json.Unmarshal(raw, &m)
	for _, k := range []string{"fare", "eta_s", "leg_s"} {
		if _, ok := m[k]; ok {
			t.Errorf("a standing taxi sends %q: %s", k, raw)
		}
	}

	// Driving empty to a stop: the leg, no fare.
	g.depart(v, to)
	vs := g.State().Vehicles[0]
	leg := v.Arrive.Sub(v.Depart).Seconds()
	if vs.LegS <= 0 || vs.LegS != tenths(leg) {
		t.Errorf("leg_s = %v, want %v", vs.LegS, tenths(leg))
	}
	if vs.EtaS <= 0 || vs.EtaS > vs.LegS {
		t.Errorf("eta_s = %v, want in (0, %v]", vs.EtaS, vs.LegS)
	}
	if vs.Fare != 0 || vs.Carrying {
		t.Errorf("an empty taxi shows fare %d, carrying %v", vs.Fare, vs.Carrying)
	}

	// Halfway along, eta_s is about half the leg.
	v.Depart = time.Now().Add(-time.Duration(leg / 2 * float64(time.Second)))
	v.Arrive = v.Depart.Add(time.Duration(leg * float64(time.Second)))
	if got := g.State().Vehicles[0].EtaS; got < leg/2-0.3 || got > leg/2+0.3 {
		t.Errorf("halfway: eta_s = %v, want about %v", got, leg/2)
	}

	// Carrying: the passenger's listed fare.
	v.Carrying = &Passenger{ID: "p1", From: from, To: to, Fare: 37}
	if vs := g.State().Vehicles[0]; vs.Fare != 37 || !vs.Carrying || vs.To != to {
		t.Errorf("carrying: fare %d, carrying %v, to %q; want 37, true, %q", vs.Fare, vs.Carrying, vs.To, to)
	}

	// Past its arrival but before the tick lands it: eta_s is never negative.
	v.Arrive = time.Now().Add(-time.Second)
	if got := g.State().Vehicles[0].EtaS; got != 0 {
		t.Errorf("past arrival: eta_s = %v, want 0", got)
	}
}
