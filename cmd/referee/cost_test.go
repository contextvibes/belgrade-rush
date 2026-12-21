package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// costOf is the cost /state carries for the taxi called name, nil when it has none.
func costOf(t *testing.T, g *Game, name string) *costView {
	t.Helper()
	for _, v := range g.State().Vehicles {
		if v.Name == name {
			return v.Cost
		}
	}
	t.Fatalf("no taxi %q in /state", name)
	return nil
}

// TestStateCarriesTheCost: /state says what each priced taxi pays a minute, its band and
// whether it is over the ceiling. A taxi under the ceiling earns; one over it
// is marked and says which limit. A taxi not priced (hosted, or not yet read) carries no
// cost. The boards' half is e2e/tests/cost.spec.js and the phone cases in watch.spec.js.
func TestStateCarriesTheCost(t *testing.T) {
	pg := newPricingGame(t)
	g := pg.g

	// Before its first read the taxi is not priced: no cost in /state.
	if c := costOf(t, g, "Cab"); c != nil {
		t.Fatalf("a cost before any read: %+v", c)
	}

	// (a) 1 vCPU, 512Mi, 3 instances, europe-west4 (near): (4×1 + 2×0.5) × 3 = 15, earning.
	pg.read()
	c := costOf(t, g, "Cab")
	if c == nil || !near(c.PerMin, 15) || c.Band != "near" || !near(c.Factor, 1) || c.Over || c.Why != "" || !c.Readable {
		t.Fatalf("under the ceiling: %+v; want 15 a minute, near, ×1, not over, readable", c)
	}
	t.Logf("under the ceiling: %+v", *c)

	// (b) 4 instances > 3: (4×1 + 2×0.5) × 4 = 20, over the ceiling, not earning.
	pg.set("1", 4)
	pg.now = pg.now.Add(defaultReadEvery)
	pg.read()
	c = costOf(t, g, "Cab")
	if c == nil || !near(c.PerMin, 20) || c.Band != "near" || !c.Over || c.Why != "4 instances > 3" || !c.Readable {
		t.Fatalf("over the ceiling: %+v; want 20 a minute, near, over, why \"4 instances > 3\"", c)
	}
	if got := pg.deliver(pg.taxi, 10); got != 0 {
		t.Fatalf("the board says over the ceiling, yet a fare of 10 added %d", got)
	}
	t.Logf("over the ceiling: %+v; a fare of 10 adds 0", *c)

	// The hosted taxi is not priced: no cost, and none in the JSON.
	if c := costOf(t, g, "Hosted"); c != nil {
		t.Fatalf("a hosted taxi carries a cost: %+v", c)
	}
	b, _ := json.Marshal(g.State())
	i := strings.Index(string(b), `"cost"`)
	if i < 0 {
		t.Fatalf("/state JSON has no cost")
	}
	if !strings.Contains(string(b), `"cost":{"per_min":20,"band":"near","factor":1,"over":true,"why":"4 instances `) || !strings.Contains(string(b), ` 3","readable":true}`) { // the ">" between is escaped by encoding/json
		t.Fatalf("/state JSON lacks the over-ceiling cost: %.200s", b[i:])
	}
	if n := strings.Count(string(b), `"cost"`); n != 1 {
		t.Fatalf("/state JSON has %d costs; want 1 (the hosted taxi has none)", n)
	}
}

// TestCostViewDoesNotCarryAReadError: a service the referee could not read is priced as
// if at the ceiling, and /state says so without the error text, which the Admin API
// can fill with a project's name.
func TestCostViewDoesNotCarryAReadError(t *testing.T) {
	p := testPricing()
	s := p.price(&runRead{URL: taxiURL, Name: taxiName, Err: "services.get: HTTP 403: PERMISSION_DENIED on projects/secret-project-7", Refused: true})
	if s.Why == "" || s.Readable || s.Over {
		t.Fatalf("fixture: %+v; want unreadable, not over, with a reason inside", s)
	}
	v := p.view(&s)
	b, _ := json.Marshal(v)
	if v.Readable || v.Over || v.Why != "" || strings.Contains(string(b), "secret-project") || strings.Contains(string(b), "403") {
		t.Fatalf("view of an unreadable read: %s; want unreadable, not over, no reason", b)
	}
	if !near(v.PerMin, (4*2+2*2)*3) {
		t.Fatalf("at the ceiling: %g a minute; want 36", v.PerMin)
	}
	t.Logf("unreadable: %s", b)
}

// TestCostViewNamesAMissingGrant: a read the Admin API refused (403 or 404, what a missing
// roles/run.viewer grant gives) reaches /state as no_grant, so the owner's page can show the
// command and the big screen can mark the car. A read that failed
// another way, and the open class, which no grant can make readable, carry no such flag.
func TestCostViewNamesAMissingGrant(t *testing.T) {
	p := testPricing()
	view := func(s priceState) string { b, _ := json.Marshal(p.view(&s)); return string(b) }

	refused := view(p.price(&runRead{URL: taxiURL, Name: taxiName, Err: "services.get: HTTP 403: PERMISSION_DENIED", Refused: true}))
	if !strings.Contains(refused, `"readable":false,"no_grant":true`) {
		t.Errorf("a refused read: %s; want readable false and no_grant true", refused)
	}
	failed := view(p.price(&runRead{URL: taxiURL, Name: taxiName, Err: "services.get: HTTP 503"}))
	if strings.Contains(failed, "no_grant") || !strings.Contains(failed, `"readable":false`) {
		t.Errorf("a read that failed another way: %s; want readable false and no no_grant", failed)
	}
	if open := view(p.openPrice()); strings.Contains(open, "no_grant") {
		t.Errorf("the open class: %s; want no no_grant", open)
	}
	t.Logf("refused: %s", refused)
}
