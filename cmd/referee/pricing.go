package main

// Running cost and the ceiling (pricing). From the latest read of a Cloud Run taxi's service
// (runread.go) the referee takes its vCPU and memory, summed over its containers,
// and its maximum instances (maxInstanceCount, the room it reserves). Each
// minute it takes
//
//	(vCPU × -price-cpu + GiB × -price-gib) × instances × the band factor
//
// from the score, the score floored at zero. The band is the region's, from
// the table in regions.go. Over the
// ceiling (-ceiling-cpu, -ceiling-gib, -ceiling-instances, each on its own) a
// delivered fare adds nothing and the score is kept; the taxi still pays.
// Under it again at the next read, it earns. A taxi whose service cannot be read
// drives and pays as if at the ceiling. The open class (a URL not on
// .run.app, never read, runread.go) pays as if at the ceiling too, at the
// europe-west4 price (openPrice), from registration. Hosted taxis are not
// priced: a hosted taxi has no URL. A loopback URL under -local-brains (a local
// preview) is not priced either. A taxi not yet read pays nothing until its first read.
//
// The numbers are placeholders, set as flags. Pricing is not kept in the snapshot: after a restart each taxi is priced again
// at its first read.

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// The placeholder numbers: a ceiling of 2 vCPU, 2 GiB and 3 instances; band factors near /
// Europe / far = 1 / 0.75 / 0.5; prices about 25% of a stock taxi's fares a minute,
// split 20 a vCPU, 10 a GiB: a stock taxi (1 vCPU, 512Mi, 1 instance, near) pays
// 25 a minute against about 100 in fares (a local run of 30 bots).
const (
	defaultCeilingCPU       = 2.0
	defaultCeilingGiB       = 2.0
	defaultCeilingInstances = 3
	defaultBandNear         = 1.0
	defaultBandEurope       = 0.75
	defaultBandFar          = 0.5
	defaultPriceCPU         = 20.0
	defaultPriceGiB         = 10.0
)

// Defaults where a read leaves a value out.
const (
	runDefaultCPU       = 1.0 // vCPU per container, Cloud Run's default
	runDefaultMemoryGiB = 0.5 // 512 MiB per container, Cloud Run's default
	// An unset maximum instances is priced as 1. Cloud Run itself lets
	// such a revision scale to 100.
	unsetMaxInstances = 1
)

// chargeEvery is how often the running cost is taken from the score.
const chargeEvery = time.Minute

type band int

const (
	bandNear band = iota
	bandEurope
	bandFar
)

func (b band) String() string {
	return [...]string{"near", "Europe", "far"}[b]
}

// pricing holds the numbers, all flags.
type pricing struct {
	CeilCPU, CeilGiB   float64
	CeilInstances      int
	PriceCPU, PriceGiB float64    // points a minute per vCPU, per GiB, per instance
	Bands              [3]float64 // factor on the running cost: near, Europe, far
}

func defaultPricing() pricing {
	return pricing{
		CeilCPU: defaultCeilingCPU, CeilGiB: defaultCeilingGiB, CeilInstances: defaultCeilingInstances,
		PriceCPU: defaultPriceCPU, PriceGiB: defaultPriceGiB,
		Bands: [3]float64{defaultBandNear, defaultBandEurope, defaultBandFar},
	}
}

func (p pricing) String() string {
	return fmt.Sprintf("%g points a minute per vCPU, %g per GiB, × instances × band (near %g, Europe %g, far %g); ceiling %g vCPU, %g GiB, %d instances",
		p.PriceCPU, p.PriceGiB, p.Bands[bandNear], p.Bands[bandEurope], p.Bands[bandFar], p.CeilCPU, p.CeilGiB, p.CeilInstances)
}

func (p pricing) check() error {
	if p.CeilCPU <= 0 || p.CeilGiB <= 0 || p.CeilInstances <= 0 {
		return fmt.Errorf("the ceiling must be above 0: %g vCPU, %g GiB, %d instances", p.CeilCPU, p.CeilGiB, p.CeilInstances)
	}
	if p.PriceCPU < 0 || p.PriceGiB < 0 {
		return fmt.Errorf("a price cannot be below 0: %g per vCPU, %g per GiB", p.PriceCPU, p.PriceGiB)
	}
	for _, f := range p.Bands {
		if f < 0 {
			return fmt.Errorf("a band factor cannot be below 0: %v", p.Bands)
		}
	}
	return nil
}

// priceState is what one read says a taxi pays.
type priceState struct {
	Readable bool // false: priced as if at the ceiling
	// NoGrant: the Admin API refused the read (403 or 404), which is what a missing
	// roles/run.viewer grant gives. The owner can fix it with the guide's command, so the
	// boards warn. False for a read that failed another way
	// (a passing API error) and for the open class, which no grant can make readable.
	NoGrant   bool
	VCPU, GiB float64
	Instances int
	Region    string // "" when the URL names none
	Band      band
	PerMin    float64 // points a minute
	Over      bool    // over the ceiling: fares add nothing
	Why       string  // which limit is over, or why the service was not read
}

func (s priceState) String() string {
	r := s.Region
	if r == "" {
		r = "no region"
	}
	head := fmt.Sprintf("%g vCPU, %g GiB, %d instances, %s (%s)", s.VCPU, round2(s.GiB), s.Instances, s.Band, r)
	if !s.Readable {
		head = "priced at the ceiling, " + head
	}
	out := fmt.Sprintf("%s: %g points a minute", head, round2(s.PerMin))
	if s.Over {
		out += "; over the ceiling, earns nothing: " + s.Why
	} else if !s.Readable {
		out += "; " + s.Why
	}
	return out
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// cost is the running cost a minute of vcpu and gib per instance, × instances × band.
func (p pricing) cost(vcpu, gib float64, instances int, b band) float64 {
	return (vcpu*p.PriceCPU + gib*p.PriceGiB) * float64(instances) * p.Bands[b]
}

// price is what a read says the taxi pays, and whether it is over the ceiling.
func (p pricing) price(rr *runRead) priceState {
	// The region comes from the URL (rr.Name is built from it); its band from the
	// table (regions.go). With no region, or one not in the table: the near
	// band, the full price.
	s := priceState{Region: regionOf(rr.Name), Band: bandNear}
	row, known := lookupRegion(s.Region)
	if known {
		s.Band = row.Band
	}
	atCeiling := func(why string) priceState {
		s.VCPU, s.GiB, s.Instances = p.CeilCPU, p.CeilGiB, p.CeilInstances
		s.PerMin = p.cost(s.VCPU, s.GiB, s.Instances, s.Band)
		s.Why = why
		return s
	}
	if !rr.OK() {
		s.NoGrant = rr.Refused
		return atCeiling("service not read: " + rr.Err) // it drives, as if at the ceiling
	}
	if !known {
		return atCeiling("region " + s.Region + " is not in the Cloud Run region table")
	}
	if got := regionOf(rr.Service.Name); got != s.Region {
		return atCeiling("the read names region " + got + ", the URL " + s.Region)
	}
	vcpu, gib, err := limits(rr.Service)
	if err != nil {
		// A limit the referee cannot parse is treated as an unreadable service.
		return atCeiling("limits not read: " + err.Error())
	}
	s.Readable = true
	s.VCPU, s.GiB, s.Instances = vcpu, gib, maxInstances(rr.Service)
	s.PerMin = p.cost(s.VCPU, s.GiB, s.Instances, s.Band)
	var over []string
	if s.VCPU > p.CeilCPU+1e-9 {
		over = append(over, fmt.Sprintf("%g vCPU > %g", s.VCPU, p.CeilCPU))
	}
	if s.GiB > p.CeilGiB+1e-9 {
		over = append(over, fmt.Sprintf("%g GiB > %g", round2(s.GiB), p.CeilGiB))
	}
	if s.Instances > p.CeilInstances {
		over = append(over, fmt.Sprintf("%d instances > %d", s.Instances, p.CeilInstances))
	}
	s.Over, s.Why = len(over) > 0, strings.Join(over, ", ")
	return s
}

// openRegion is the region the open class is priced in: the one the guide tells
// attendees to use.
const openRegion = "europe-west4"

// openPrice is what a taxi pays whose URL is not a Cloud Run service: the ceiling.
func (p pricing) openPrice() priceState {
	s := priceState{Region: openRegion, Band: bandNear,
		VCPU: p.CeilCPU, GiB: p.CeilGiB, Instances: p.CeilInstances,
		Why: "not a Cloud Run service (.run.app): priced as if at the ceiling"}
	if row, ok := lookupRegion(openRegion); ok {
		s.Band = row.Band
	}
	s.PerMin = p.cost(s.VCPU, s.GiB, s.Instances, s.Band)
	return s
}

// costView is what /state says of a taxi's price, for the two boards.
// Absent for a taxi that is not priced: a hosted one, or one not yet read. A read the
// referee could not make carries no reason, so an error from the Admin API (which can
// name a project) never reaches a board.
type costView struct {
	PerMin   float64 `json:"per_min"`       // points a minute
	Band     string  `json:"band"`          // near, Europe or far
	Factor   float64 `json:"factor"`        // the band's factor on the running cost
	Over     bool    `json:"over"`          // over the ceiling: fares add nothing, the cost is still taken
	Why      string  `json:"why,omitempty"` // which limit is over, e.g. "4 instances > 3"
	Readable bool    `json:"readable"`      // false: priced as if at the ceiling
	// NoGrant: the read was refused, most likely for want of the run.viewer grant. The owner's
	// page shows the command that fixes it and the big screen marks the car.
	NoGrant bool `json:"no_grant,omitempty"`
}

// view is the taxi's price for /state; nil when it has none. Called under g.mu.
func (p pricing) view(s *priceState) *costView {
	if s == nil {
		return nil
	}
	v := &costView{PerMin: round2(s.PerMin), Band: s.Band.String(), Factor: p.Bands[s.Band], Over: s.Over, Readable: s.Readable, NoGrant: s.NoGrant}
	if s.Over {
		v.Why = s.Why // only limits, numbers and units: never an error text
	}
	return v
}

// regionOf is the {location} of projects/{p}/locations/{location}/services/{s}.
func regionOf(name string) string {
	parts := strings.Split(name, "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == "locations" {
			return parts[i+1]
		}
	}
	return ""
}

// limits sums the vCPU and memory limits over the service's containers. A
// container with no limit gets Cloud Run's default for it.
func limits(s *runService) (vcpu, gib float64, err error) {
	if len(s.Template.Containers) == 0 {
		return runDefaultCPU, runDefaultMemoryGiB, nil
	}
	for _, c := range s.Template.Containers {
		cpu, mem := runDefaultCPU, runDefaultMemoryGiB
		if v, ok := c.Resources.Limits["cpu"]; ok {
			if cpu, err = parseCPU(v); err != nil {
				return 0, 0, err
			}
		}
		if v, ok := c.Resources.Limits["memory"]; ok {
			if mem, err = parseMemoryGiB(v); err != nil {
				return 0, 0, err
			}
		}
		vcpu += cpu
		gib += mem
	}
	return vcpu, gib, nil
}

// maxInstances is the room a taxi reserves. In manual scaling it is the
// manual count. Otherwise it is the lesser of the service-level and the
// revision-level maximum that are set ("Effective maximum instance limit is the
// lesser value between revision-level maximum instances and service-level maximum
// instances", run/docs/configuring/max-instances, read 2026-12-01), and 1 when
// neither is (unsetMaxInstances). `gcloud run deploy --max-instances` sets the
// revision's, `--max` the service's. The API leaves an unset field out of its
// answer, which reads as 0 here.
func maxInstances(s *runService) int {
	if s.Scaling.ScalingMode == "MANUAL" {
		return s.Scaling.ManualInstanceCount
	}
	rev, svc := s.Template.Scaling.MaxInstanceCount, s.Scaling.MaxInstanceCount
	switch {
	case rev > 0 && svc > 0:
		return min(rev, svc)
	case rev > 0:
		return rev
	case svc > 0:
		return svc
	default:
		return unsetMaxInstances
	}
}

// parseCPU reads a CPU limit: "1", "0.5", "1000m".
func parseCPU(v string) (float64, error) {
	t := strings.TrimSpace(v)
	scale := 1.0
	if strings.HasSuffix(t, "m") {
		t, scale = strings.TrimSuffix(t, "m"), 0.001
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil || f < 0 || math.IsInf(f, 0) || math.IsNaN(f) {
		return 0, fmt.Errorf("cpu limit %q: want a number of vCPU such as 1, 0.5 or 1000m", v)
	}
	return f * scale, nil
}

// parseMemoryGiB reads a memory limit in GiB: "512Mi", "1Gi", "2G", or plain bytes.
// Ki, Mi, Gi, Ti are powers of 1024; k, M, G, T are powers of 1000.
func parseMemoryGiB(v string) (float64, error) {
	t := strings.TrimSpace(v)
	units := []struct {
		suffix string
		bytes  float64
	}{
		{"Ki", 1 << 10}, {"Mi", 1 << 20}, {"Gi", 1 << 30}, {"Ti", 1 << 40},
		{"k", 1e3}, {"K", 1e3}, {"M", 1e6}, {"G", 1e9}, {"T", 1e12},
	}
	mult := 1.0
	for _, u := range units {
		if strings.HasSuffix(t, u.suffix) {
			t, mult = strings.TrimSuffix(t, u.suffix), u.bytes
			break
		}
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil || f < 0 || math.IsInf(f, 0) || math.IsNaN(f) {
		return 0, fmt.Errorf("memory limit %q: want a size such as 512Mi, 1Gi or 2G", v)
	}
	return f * mult / (1 << 30), nil
}

// priceRead runs after every read of a taxi's service: its price until the next.
func (g *Game) priceRead(id string, rr *runRead) {
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.vehicleByID(id)
	if v == nil || v.URL != rr.URL || v.Class == classHosted {
		return // re-pointed since, or hosted
	}
	s := g.pricing.price(rr)
	if v.price == nil || s.String() != v.price.String() {
		g.logf("pricing: %s %s %s", v.ID, v.URL, s)
	}
	v.price = &s
}

// unprice drops a taxi's price on a re-point: the new URL is priced at its own
// read. Called under g.mu.
func (g *Game) unprice(v *Vehicle) {
	v.price, v.costOwed = nil, 0
}

// earns says whether a delivery by v adds its fare: not while over the ceiling.
// Called under g.mu.
func (g *Game) earns(v *Vehicle) bool {
	return v.price == nil || !v.price.Over
}

// charge takes one minute's running cost from every priced taxi, the score
// floored at zero. Parts of a point are carried to the next minute. Called
// under g.mu.
func (g *Game) charge() {
	for _, v := range g.order {
		if v.price == nil || v.Class == classHosted {
			continue
		}
		v.costOwed += v.price.PerMin
		whole := int(v.costOwed)
		v.costOwed -= float64(whole)
		v.CostPaid += whole
		before := v.Score
		v.Score -= whole
		if v.Score < 0 {
			v.Score = 0
		}
		g.tally(v, v.Score-before)     // rolling.go: what was really taken
		g.logCharge(v, before-v.Score) // events.go: nothing while off
	}
}
