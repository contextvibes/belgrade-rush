package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// testPricing is the placeholder ceiling and bands with round prices, so a test
// can say a cost by hand: 4 points a minute per vCPU, 2 per GiB.
func testPricing() pricing {
	p := defaultPricing()
	p.PriceCPU, p.PriceGiB = 4, 2
	return p
}

// serviceWith is the fixture service (runread_test.go) with its limits and
// scaling changed by edit.
func serviceWith(t *testing.T, edit func(s *runService)) *runService {
	t.Helper()
	var s runService
	if err := json.Unmarshal([]byte(taxiServiceJSON), &s); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(&s)
	}
	return &s
}

// readOf is a read of s for the service name, s's own name in the same region,
// as the Admin API answers for a deterministic URL.
func readOf(name string, s *runService) *runRead {
	if s != nil {
		s.Name = "projects/attendee-proj/locations/" + regionOf(name) + "/services/taxi"
	}
	return &runRead{URL: taxiURL, Name: name, Service: s, Policy: &iamPolicy{}}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// TestPricingUnitForms: each unit form Cloud Run writes, and some the parser must refuse.
func TestPricingUnitForms(t *testing.T) {
	cpu := map[string]float64{"1": 1, "0.5": 0.5, "1000m": 1, "2": 2, "4": 4, "8": 8, "250m": 0.25, "0.08": 0.08}
	for in, want := range cpu {
		got, err := parseCPU(in)
		if err != nil || !near(got, want) {
			t.Errorf("parseCPU(%q) = %g, %v; want %g", in, got, err, want)
		} else {
			t.Logf("cpu    %-6q → %g vCPU", in, got)
		}
	}
	mem := map[string]float64{"512Mi": 0.5, "1Gi": 1, "2G": 2e9 / (1 << 30), "2Gi": 2, "1024Mi": 1, "4Gi": 4, "536870912": 0.5, "500M": 5e8 / (1 << 30)}
	for in, want := range mem {
		got, err := parseMemoryGiB(in)
		if err != nil || !near(got, want) {
			t.Errorf("parseMemoryGiB(%q) = %g, %v; want %g", in, got, err, want)
		} else {
			t.Logf("memory %-9q → %.4f GiB", in, got)
		}
	}
	for _, bad := range []string{"", "one", "-1", "1x", "m"} {
		if _, err := parseCPU(bad); err == nil {
			t.Errorf("parseCPU(%q) took it; want an error", bad)
		}
		if _, err := parseMemoryGiB(bad); err == nil {
			t.Errorf("parseMemoryGiB(%q) took it; want an error", bad)
		}
	}
}

// TestPricingCeilings: at the ceiling a taxi earns; over any one of its three
// limits it does not, and the reason names that limit. Its cost is still the
// formula's (it keeps paying).
func TestPricingCeilings(t *testing.T) {
	p := testPricing()
	cases := []struct {
		name     string
		cpu, mem string
		max      int
		over     string // "" when not over
		perMin   float64
	}{
		{"the fixture: 1 vCPU, 512Mi, 3 instances", "1", "512Mi", 3, "", (4*1 + 2*0.5) * 3},
		{"at the ceiling: 2 vCPU, 2Gi, 3 instances", "2", "2Gi", 3, "", (4*2 + 2*2) * 3},
		{"over on vCPU", "4", "2Gi", 3, "4 vCPU > 2", (4*4 + 2*2) * 3},
		{"over on memory", "2", "4Gi", 3, "4 GiB > 2", (4*2 + 2*4) * 3},
		{"over on instances", "1", "512Mi", 4, "4 instances > 3", (4*1 + 2*0.5) * 4},
		{"over on all three", "8", "4Gi", 10, "8 vCPU > 2, 4 GiB > 2, 10 instances > 3", (4*8 + 2*4) * 10},
	}
	for _, c := range cases {
		s := serviceWith(t, func(s *runService) {
			s.Template.Containers[0].Resources.Limits = map[string]string{"cpu": c.cpu, "memory": c.mem}
			s.Scaling.MaxInstanceCount = c.max
		})
		got := p.price(readOf(taxiName, s))
		if got.Over != (c.over != "") || got.Why != c.over || !near(got.PerMin, c.perMin) {
			t.Errorf("%s: over %v %q, %g a minute; want over %v %q, %g", c.name, got.Over, got.Why, got.PerMin, c.over != "", c.over, c.perMin)
		} else {
			t.Logf("%-42s → %s", c.name, got)
		}
	}
}

// TestPricingBands: the three bands (regions.go), each priced by its factor.
func TestPricingBands(t *testing.T) {
	p := testPricing()
	base := (4*1 + 2*0.5) * 3.0 // the fixture's cost before the band
	cases := []struct {
		region string
		band   band
		factor float64
	}{
		{"europe-west4", bandNear, 1},
		{"europe-west1", bandEurope, 0.75},
		{"europe-west3", bandEurope, 0.75},
		{"europe-north2", bandEurope, 0.75},
		{"us-central1", bandFar, 0.5},
		{"me-west1", bandFar, 0.5},
		{"asia-southeast3", bandFar, 0.5},
	}
	for _, c := range cases {
		name := "projects/000000000000/locations/" + c.region + "/services/taxi"
		got := p.price(readOf(name, serviceWith(t, nil)))
		if got.Region != c.region || got.Band != c.band || !near(got.PerMin, base*c.factor) {
			t.Errorf("%s: %s band, %g a minute; want %s, %g", c.region, got.Band, got.PerMin, c.band, base*c.factor)
		} else {
			t.Logf("%-16s → %s", c.region, got)
		}
	}
}

// TestPricingMaxInstances: the price counts the reserved room, the lesser of the
// service's and the revision's maximum that are set, and 1 when neither is
// ("Unset counts as 1"); an explicitly set value counts as set, 100 included.
func TestPricingMaxInstances(t *testing.T) {
	cases := []struct {
		name          string
		svc, rev, man int
		mode          string
		want          int
	}{
		{"neither set: counts as 1", 0, 0, 0, "AUTOMATIC", 1},
		{"--max-instances 100, set explicitly", 0, 100, 0, "AUTOMATIC", 100},
		{"--max-instances 1 (revision)", 0, 1, 0, "AUTOMATIC", 1},
		{"--max-instances 5 (revision)", 0, 5, 0, "AUTOMATIC", 5},
		{"--max 3 (service)", 3, 0, 0, "AUTOMATIC", 3},
		{"both: the lesser", 5, 2, 0, "AUTOMATIC", 2},
		{"manual scaling, 2", 0, 0, 2, "MANUAL", 2},
	}
	for _, c := range cases {
		s := serviceWith(t, func(s *runService) {
			s.Scaling.MaxInstanceCount, s.Template.Scaling.MaxInstanceCount = c.svc, c.rev
			s.Scaling.ManualInstanceCount, s.Scaling.ScalingMode = c.man, c.mode
		})
		if got := maxInstances(s); got != c.want {
			t.Errorf("%s: %d; want %d", c.name, got, c.want)
		} else {
			t.Logf("%-36s → %d", c.name, got)
		}
	}
}

// TestPricingUnreadable: a Cloud Run taxi the referee cannot read drives
// and pays as if at the ceiling, and is not over it.
func TestPricingUnreadable(t *testing.T) {
	p := testPricing()
	atCeiling := (4*2 + 2*2) * 3.0
	cases := []struct {
		name string
		rr   *runRead
		want float64
	}{
		{"refused, europe-west4", &runRead{URL: taxiURL, Name: taxiName, Err: "services.get: HTTP 403: PERMISSION_DENIED", Refused: true}, atCeiling},
		{"refused, us-central1 (far)", &runRead{Name: "projects/1/locations/us-central1/services/taxi", Err: "services.get: HTTP 403"}, atCeiling * 0.5},
		{"no service in the URL", &runRead{URL: "https://taxi-abcd1234ef-ez.a.run.app", Err: "not a deterministic .run.app URL, so it names no service"}, atCeiling},
		{"a limit it cannot parse", readOf(taxiName, serviceWith(t, func(s *runService) {
			s.Template.Containers[0].Resources.Limits["cpu"] = "lots"
		})), atCeiling},
	}
	for _, c := range cases {
		got := p.price(c.rr)
		if got.Readable || got.Over || !near(got.PerMin, c.want) {
			t.Errorf("%s: readable %v, over %v, %g a minute; want unreadable, not over, %g", c.name, got.Readable, got.Over, got.PerMin, c.want)
		} else {
			t.Logf("%-28s → %s", c.name, got)
		}
	}
}

// TestPricingSumsContainers: a sidecar's limits add to the main container's.
func TestPricingSumsContainers(t *testing.T) {
	s := serviceWith(t, nil)
	s.Template.Containers = append(s.Template.Containers, s.Template.Containers[0])
	s.Template.Containers[1].Resources.Limits = map[string]string{"cpu": "500m", "memory": "1Gi"}
	vcpu, gib, err := limits(s)
	if err != nil || !near(vcpu, 1.5) || !near(gib, 1.5) {
		t.Fatalf("limits = %g vCPU, %g GiB, %v; want 1.5, 1.5", vcpu, gib, err)
	}
}

// pricingGame is a game with one Cloud Run taxi and one hosted taxi, the Admin
// API faked, its service's limits and maximum instances set by the test.
type pricingGame struct {
	g      *Game
	api    *fakeRunAPI
	now    time.Time
	lines  []string
	mu     sync.Mutex
	cpu    string
	max    int
	taxi   *Vehicle
	hosted *Vehicle
}

func newPricingGame(t *testing.T) *pricingGame {
	pg := &pricingGame{now: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC), cpu: "1", max: 3}
	pg.api = newFakeRunAPI(t, true)
	pg.api.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ":getIamPolicy") {
			fmt.Fprint(w, taxiPolicyJSON)
			return
		}
		pg.mu.Lock()
		cpu, max := pg.cpu, pg.max
		pg.mu.Unlock()
		s := strings.Replace(taxiServiceJSON, `"cpu":"1"`, `"cpu":"`+cpu+`"`, 1)
		s = strings.Replace(s, `"maxInstanceCount":3`, fmt.Sprintf(`"maxInstanceCount":%d`, max), 1)
		fmt.Fprint(w, s)
	})
	routes, _ := loadRoutes("", t.TempDir()+"/routes.json", time.Hour)
	pg.g = NewGame(routes, "straight", 20, 2*time.Second)
	pg.g.pricing = testPricing()
	pg.g.runs = pg.g.wire(testReader(pg.api, defaultReadEvery, &pg.now, &pg.lines))
	pg.g.runs.probe = nil // pricing does not need the proof's probe
	pg.g.logger = func(f string, a ...any) {
		pg.mu.Lock()
		pg.lines = append(pg.lines, fmt.Sprintf(f, a...))
		pg.mu.Unlock()
	}
	var err error
	if pg.taxi, err = pg.g.Register("Cab", taxiURL, ""); err != nil {
		t.Fatal(err)
	}
	if pg.hosted, err = pg.g.Register("Hosted", "", ""); err != nil {
		t.Fatal(err)
	}
	return pg
}

// read runs the reads that are due, the way the read loop does.
func (pg *pricingGame) read() {
	for _, j := range pg.g.runs.due() {
		pg.g.runs.do(context.Background(), j)
	}
}

func (pg *pricingGame) set(cpu string, max int) {
	pg.mu.Lock()
	pg.cpu, pg.max = cpu, max
	pg.mu.Unlock()
}

// deliver drops a passenger of the given fare through step and returns what it
// added to the score.
func (pg *pricingGame) deliver(v *Vehicle, fare int) int {
	pg.g.mu.Lock()
	before := v.Score
	v.Carrying = &Passenger{ID: "p", Fare: fare}
	v.To, v.Arrive, v.lastAsk, v.pending = landmarks[1].ID, time.Now().Add(-time.Second), time.Now(), true
	pg.g.mu.Unlock()
	pg.g.step()
	pg.g.mu.Lock()
	defer pg.g.mu.Unlock()
	v.pending = false
	return v.Score - before
}

// minute lets one charge minute pass, through step.
func (pg *pricingGame) minute() {
	pg.g.mu.Lock()
	pg.g.lastCharge = time.Now().Add(-chargeEvery)
	pg.taxi.pending = true // no move is asked: the taxi URL is not served here
	pg.g.mu.Unlock()
	pg.g.step()
	pg.g.mu.Lock()
	pg.taxi.pending = false
	pg.g.mu.Unlock()
}

func (pg *pricingGame) score(v *Vehicle) int {
	pg.g.mu.Lock()
	defer pg.g.mu.Unlock()
	return v.Score
}

func (pg *pricingGame) perMin() float64 {
	pg.g.mu.Lock()
	defer pg.g.mu.Unlock()
	if pg.taxi.price == nil {
		return -1
	}
	return pg.taxi.price.PerMin
}

// TestPricingInTheGame: the running cost is taken each minute, a higher CPU
// shows a higher cost at the next read (the guide's `--cpu 2`), over the ceiling
// a fare adds nothing while the cost is still taken, under it again it earns,
// the score floors at zero, and the hosted taxi is never priced.
func TestPricingInTheGame(t *testing.T) {
	pg := newPricingGame(t)
	g := pg.g

	// Before its first read the taxi is not priced.
	if got := pg.perMin(); got != -1 {
		t.Fatalf("priced before any read: %g", got)
	}
	pg.read()
	if got := pg.perMin(); !near(got, 15) { // (4×1 + 2×0.5) × 3 × near 1
		t.Fatalf("1 vCPU, 512Mi, 3 instances: %g a minute; want 15", got)
	}
	g.mu.Lock()
	pg.taxi.Score, pg.hosted.Score = 100, 100
	g.mu.Unlock()
	pg.minute()
	if s, h := pg.score(pg.taxi), pg.score(pg.hosted); s != 85 || h != 100 {
		t.Fatalf("after a minute: taxi %d, hosted %d; want 85 (paid 15), 100 (not priced)", s, h)
	}
	t.Logf("1 vCPU: 15 a minute; score 100 → 85; hosted 100 → 100")

	// `gcloud run services update my-taxi --cpu 2`: a higher cost at the next read.
	pg.set("2", 3)
	pg.now = pg.now.Add(defaultReadEvery)
	pg.read()
	if got := pg.perMin(); !near(got, 27) { // (4×2 + 2×0.5) × 3
		t.Fatalf("after --cpu 2: %g a minute; want 27", got)
	}
	t.Logf("--cpu 2: 27 a minute at the next read")
	if got := pg.deliver(pg.taxi, 10); got != 10 {
		t.Fatalf("under the ceiling a fare of 10 added %d", got)
	}

	// Over the ceiling (4 instances > 3): fares add nothing, the cost is still taken.
	pg.set("2", 4)
	pg.now = pg.now.Add(defaultReadEvery)
	pg.read()
	if got := pg.deliver(pg.taxi, 10); got != 0 {
		t.Fatalf("over the ceiling a fare of 10 added %d; want 0", got)
	}
	before := pg.score(pg.taxi)
	pg.minute()
	if paid := before - pg.score(pg.taxi); paid != 36 { // (4×2 + 2×0.5) × 4
		t.Fatalf("over the ceiling it paid %d; want 36 (it keeps paying)", paid)
	}
	t.Logf("4 instances: over the ceiling; a fare of 10 adds 0; paid 36")

	// Under it again at the next read: it earns.
	pg.set("1", 3)
	pg.now = pg.now.Add(defaultReadEvery)
	pg.read()
	if got := pg.deliver(pg.taxi, 10); got != 10 {
		t.Fatalf("back under the ceiling a fare of 10 added %d; want 10", got)
	}

	// The score floors at zero.
	g.mu.Lock()
	pg.taxi.Score = 5
	g.mu.Unlock()
	pg.minute()
	if s := pg.score(pg.taxi); s != 0 {
		t.Fatalf("score 5 paying 15: %d; want 0", s)
	}
	t.Logf("score 5 paying 15 → 0")

	// A re-point drops the price until the new URL's read.
	if _, err := g.Register("Cab", "https://cab-000000000000.us-central1.run.app", pg.taxi.Token); err != nil {
		t.Fatal(err)
	}
	if got := pg.perMin(); got != -1 {
		t.Fatalf("priced after a re-point, before its read: %g", got)
	}
	found := false
	for _, l := range pg.lines {
		if strings.HasPrefix(l, "pricing: v1 "+taxiURL+" 2 vCPU") {
			found = true
		}
	}
	if !found {
		t.Errorf("no pricing log line for the --cpu 2 read; lines: %q", pg.lines)
	}
}

// TestPricingCarriesParts: 2.5 points a minute is taken as 2, 3, 2, 3.
func TestPricingCarriesParts(t *testing.T) {
	g := NewGame(nil, "straight", 20, time.Second)
	v := &Vehicle{ID: "v1", Score: 100, price: &priceState{PerMin: 2.5}}
	g.order = []*Vehicle{v}
	var paid []int
	for i := 0; i < 4; i++ {
		before := v.Score
		g.charge()
		paid = append(paid, before-v.Score)
	}
	if fmt.Sprint(paid) != "[2 3 2 3]" || v.CostPaid != 10 {
		t.Fatalf("paid %v, CostPaid %d; want [2 3 2 3], 10", paid, v.CostPaid)
	}
}

// TestPricingStockTaxi: at the flags' defaults a stock taxi, deployed with no
// maximum instances (Cloud Run's 1 vCPU and 512Mi), pays 25 a minute in
// europe-west4 and is under the ceiling; set explicitly to 100, it is over.
func TestPricingStockTaxi(t *testing.T) {
	p := defaultPricing()
	stock := serviceWith(t, func(s *runService) { s.Scaling.MaxInstanceCount = 0 })
	got := p.price(readOf(taxiName, stock))
	if got.Instances != 1 || got.Over || !near(got.PerMin, 25) {
		t.Fatalf("stock taxi: %s; want 1 instance, 25 points a minute, not over", got)
	}
	t.Logf("stock taxi, nothing set → %s", got)
	stock.Template.Scaling.MaxInstanceCount = 100
	got = p.price(readOf(taxiName, stock))
	if got.Instances != 100 || !got.Over {
		t.Fatalf("--max-instances 100: %s; want 100 instances, over the ceiling", got)
	}
	t.Logf("--max-instances 100  → %s", got)
}

// TestPricingFlags: the placeholders are the flags' defaults, and a bad
// ceiling or price is refused.
func TestPricingFlags(t *testing.T) {
	p := defaultPricing()
	if p.CeilCPU != 2 || p.CeilGiB != 2 || p.CeilInstances != 3 || p.Bands != [3]float64{1, 0.75, 0.5} ||
		p.PriceCPU != 20 || p.PriceGiB != 10 {
		t.Fatalf("placeholders %+v; want ceiling 2 vCPU, 2 GiB, 3 instances, bands 1/0.75/0.5, prices 20 and 10", p)
	}
	if err := p.check(); err != nil {
		t.Fatalf("defaults refused: %v", err)
	}
	for _, bad := range []func(*pricing){
		func(p *pricing) { p.CeilCPU = 0 },
		func(p *pricing) { p.CeilInstances = 0 },
		func(p *pricing) { p.PriceGiB = -1 },
		func(p *pricing) { p.Bands[bandFar] = -0.5 },
	} {
		q := defaultPricing()
		bad(&q)
		if q.check() == nil {
			t.Errorf("%+v taken; want refused", q)
		}
	}
}
