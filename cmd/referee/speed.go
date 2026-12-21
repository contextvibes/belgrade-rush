package main

// The speed factor: a fast answer earns more on each
// fare. Off by default, and then every fare is what it was. On (-speed), a delivered
// fare is multiplied by
//
//	base - slope × the answer time in seconds
//
// never below speedFloor, on the smoothed answer time the referee keeps per taxi
// (LatencyMs, the board's ms), read at the delivery. It is multiplied with the private
// factor and the fare is rounded once (fareFor, proof.go). At 1.1 and 1.0: 40 ms earns
// ×1.06, 200 ms ×0.9, 500 ms ×0.6. The same rule for every taxi, a hosted one too. A
// taxi with no answer time yet earns ×1. Over the ceiling a fare still adds nothing.
//
// A re-point to another URL starts the answer time again, while the rule is on: a taxi
// that moves region is not judged on its old one. The board's ms then reads 0 until the
// new URL's first answer, which seeds the average whole, as a first answer always has.
//
// The slope is not set from measured answer times: nobody has measured the regions.

import (
	"fmt"
	"math"
)

const (
	defaultSpeedBase  = 1.1
	defaultSpeedSlope = 1.0 // off the factor per second of answer time
	// speedFloor is the least a fare is multiplied by. The defaults reach it at 800 ms.
	speedFloor = 0.3
)

type speedRule struct {
	On          bool
	Base, Slope float64
}

func defaultSpeed() speedRule { return speedRule{Base: defaultSpeedBase, Slope: defaultSpeedSlope} }

func (s speedRule) String() string {
	if !s.On {
		return "off: the answer time does not change a fare"
	}
	return fmt.Sprintf("on: each fare × (%g - %g × answer time in seconds), never below ×%g", s.Base, s.Slope, speedFloor)
}

func (s speedRule) check() error {
	if !(s.Base >= speedFloor) || math.IsInf(s.Base, 0) {
		return fmt.Errorf("the base %g must be a number not below the floor %g", s.Base, speedFloor)
	}
	if !(s.Slope >= 0) || math.IsInf(s.Slope, 0) {
		return fmt.Errorf("the slope %g must be a number not below 0", s.Slope)
	}
	return nil
}

// factor is what a fare is multiplied by at a smoothed answer time of ms; 0 is none yet.
func (s speedRule) factor(ms float64) float64 {
	if !s.On || ms == 0 {
		return 1
	}
	return max(speedFloor, s.Base-s.Slope*ms/1000)
}

// formula is the rule in words, for the guide (site.go).
func (s speedRule) formula() string {
	if s.Slope == 1 {
		return fmt.Sprintf("%g minus your answer time in seconds", s.Base)
	}
	return fmt.Sprintf("%g minus %g times your answer time in seconds", s.Base, s.Slope)
}

// speedView is the rule in /state, there only while it is on.
type speedView struct {
	Base  float64 `json:"base"`
	Slope float64 `json:"slope"`
	Floor float64 `json:"floor"`
}

func (s speedRule) view() *speedView {
	if !s.On {
		return nil
	}
	return &speedView{s.Base, s.Slope, speedFloor}
}

// shown is a taxi's factor in /state, to two decimals; 0, so left out, while the rule is off.
func (s speedRule) shown(ms float64) float64 {
	if !s.On {
		return 0
	}
	return round2(s.factor(ms))
}

// retime starts v's answer time again after a re-point to another URL, while the rule is
// on. Called under g.mu.
func (g *Game) retime(v *Vehicle) {
	if g.speed.On {
		v.LatencyMs = 0
	}
}

// countsFor says whether an answer from url goes into v's answer time. Not, while the
// rule is on, when v was re-pointed during the ask: that answer is the old URL's. Called
// under g.mu.
func (g *Game) countsFor(v *Vehicle, url string) bool {
	return !g.speed.On || v.Class == classHosted || url == v.URL
}
