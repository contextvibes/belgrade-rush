package main

import (
	"errors"
	"testing"
	"time"
)

// The two fairness holes, closed. The open class (a URL off .run.app) pays as if at the ceiling, and
// one car address gets one taxi.

func fairGame(t *testing.T) *Game {
	t.Helper()
	g := NewGame(nil, "test", 1, time.Second)
	g.pricing = testPricing()
	return g
}

// A car off .run.app is priced at the ceiling (2 vCPU, 2 GiB, 3 instances) at once,
// pays it each minute, stays in the own class, and a Cloud Run URL is not given this
// price (it waits for its read). Re-pointing off and onto .run.app follows.
func TestOpenClassPaysTheCeiling(t *testing.T) {
	g := fairGame(t)
	open, err := g.Register("Tunnel", "https://car.example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	cloud, err := g.Register("Cab", "https://cab-1.europe-west4.run.app", "")
	if err != nil {
		t.Fatal(err)
	}
	want := (2*4.0 + 2*2.0) * 3 // testPricing: 4 a vCPU, 2 a GiB; europe-west4 is the near band
	if open.price == nil || !near(open.price.PerMin, want) || open.price.Over {
		t.Fatalf("open class price %+v, want %g a minute and not over the ceiling", open.price, want)
	}
	if got := g.pricing.view(open.price); got == nil || got.Readable {
		t.Fatalf("view %+v, want a cost marked not readable (priced at the ceiling)", got)
	}
	if cloud.price != nil {
		t.Fatalf("a Cloud Run car is priced from its read, not at registration: %+v", cloud.price)
	}
	if classOf(open) != classOwn {
		t.Fatalf("class %q, want %q: the open class ranks with the own cars", classOf(open), classOwn)
	}

	open.Score = 100
	g.mu.Lock()
	g.lastCharge = time.Now().Add(-chargeEvery)
	g.charge()
	g.mu.Unlock()
	if open.Score != 100-int(want) {
		t.Fatalf("score %d after a minute, want %d", open.Score, 100-int(want))
	}

	// Re-point onto Cloud Run: the open price is dropped, the read prices it. And back.
	if _, err := g.Register("Tunnel", "https://tunnel-1.europe-west4.run.app", open.Token); err != nil {
		t.Fatal(err)
	}
	if open.price != nil {
		t.Fatalf("re-pointed to .run.app, price %+v, want none until its read", open.price)
	}
	if _, err := g.Register("Tunnel", "https://car.example.com", open.Token); err != nil {
		t.Fatal(err)
	}
	if open.price == nil || !near(open.price.PerMin, want) {
		t.Fatalf("re-pointed off .run.app, price %+v, want the ceiling", open.price)
	}

	// A restart prices it again, with no read to do it.
	g2 := fairGame(t)
	g2.Restore(g.Snapshot())
	if r := g2.vehicles["Tunnel"]; r == nil || r.price == nil || !near(r.price.PerMin, want) {
		t.Fatalf("restored %+v, want the ceiling price again", r)
	}
}

// A hosted taxi and, under -local-brains, a loopback car stay unpriced.
func TestOpenClassExemptions(t *testing.T) {
	g := fairGame(t)
	h, _ := g.Register("Phone", "", "")
	if h.price != nil {
		t.Fatalf("hosted taxi priced: %+v", h.price)
	}
	if v, _ := g.Register("Local", "http://127.0.0.1:9090/b/0", ""); v.price == nil {
		t.Fatal("flag off, a loopback URL must be priced like any open car")
	}
	on := true
	old := *localBrains
	*localBrains = on
	defer func() { *localBrains = old }()
	v, err := g.Register("Local2", "http://127.0.0.1:9090/b/1", "")
	if err != nil || v.price != nil {
		t.Fatalf("-local-brains loopback car: price %+v, err %v; want unpriced", v.price, err)
	}
}

// One address, one taxi: a second name at the same host is refused, whatever the path,
// case or trailing dot; the owner re-registering with its token is not; a free address
// and hosted taxis are not counted; a re-point onto a taken address is refused and
// leaves the car where it was; a freed address can be taken.
func TestOneTaxiPerAddress(t *testing.T) {
	g := fairGame(t)
	a, err := g.Register("A", "https://cabs.example.com/a", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"https://cabs.example.com/b", "https://CABS.example.com./c", "https://cabs.example.com"} {
		if _, err := g.Register("B"+u, u, ""); !errors.Is(err, errURLTaken) {
			t.Errorf("second taxi at %s: err %v, want errURLTaken", u, err)
		}
	}
	if len(g.order) != 1 {
		t.Fatalf("%d vehicles, want only the first", len(g.order))
	}
	if _, err := g.Register("A", "https://cabs.example.com/a", a.Token); err != nil {
		t.Fatalf("the owner registering again: %v", err)
	}
	if _, err := g.Register("A", "https://cabs.example.com/other", a.Token); err != nil {
		t.Fatalf("the owner moving its path: %v", err)
	}
	if _, err := g.Register("H1", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Register("H2", "", ""); err != nil {
		t.Fatalf("hosted taxis have no address and are not capped: %v", err)
	}
	b, err := g.Register("B", "https://other.example.com", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Register("B", "https://cabs.example.com/x", b.Token); !errors.Is(err, errURLTaken) {
		t.Fatalf("re-point onto a taken address: err %v, want errURLTaken", err)
	}
	if b.URL != "https://other.example.com" {
		t.Fatalf("refused re-point moved the car to %s", b.URL)
	}
	if _, err := g.Register("A", "https://a2.example.com", a.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Register("C", "https://cabs.example.com", ""); err != nil {
		t.Fatalf("an address its owner left is free: %v", err)
	}
}

// Under -local-brains the bots, the load check and the e2e share one loopback host.
func TestAddressCapOffForLocalBrains(t *testing.T) {
	g := fairGame(t)
	old := *localBrains
	*localBrains = true
	defer func() { *localBrains = old }()
	for i, u := range []string{"http://localhost:9090/b/0", "http://localhost:9090/b/1", "http://127.0.0.1:9090"} {
		if _, err := g.Register(string(rune('A'+i)), u, ""); err != nil {
			t.Fatalf("%s: %v", u, err)
		}
	}
	if _, err := g.Register("X", "https://cabs.example.com", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Register("Y", "https://cabs.example.com", ""); !errors.Is(err, errURLTaken) {
		t.Fatalf("a public URL is still capped under -local-brains: %v", err)
	}
}
