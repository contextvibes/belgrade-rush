package main

// The proof that a Cloud Run taxi is private, and the factor it earns
// (docs/secure-taxi-design.md § 4). A taxi is proven when, together:
//  1. an unauthenticated probe, one POST /move with no token, gets anything but a
//     valid 200;
//  2. the latest read of its service (runread.go) shows the invoker check on, no
//     binding to allUsers or allAuthenticatedUsers under any role, and the
//     registered URL among the service's urls[];
//  3. the referee's own latest call, with its ID token (idtoken.go), succeeded.
//
// It is checked again at every read, every -read-every. A proven taxi earns
// each delivered fare × -private-factor (1.5 by default). A failed check is
// forgiven -proof-grace times in a row (1 by default); one more and the proof
// is lost: the taxi earns ×1 from then on, keeps its score, and earns the factor
// again once a check passes. The three numbers are flags with middle defaults.
// Hosted, open-class and public taxis never earn it. The proof is not kept in the
// snapshot: after a restart every taxi is proven again.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"time"
)

const (
	defaultPrivateFactor = 1.5 // -private-factor's default
	defaultProofGrace    = 1   // -proof-grace's default: one failed check forgiven
)

// readSaysPrivate is observation 2. It says why the read does not show a
// private service, or "".
func readSaysPrivate(rr *runRead, url string) string {
	if !rr.OK() {
		return "service not read: " + rr.Err
	}
	if rr.Service.InvokerIamDisabled {
		return "public: invokerIamDisabled is true"
	}
	for _, b := range rr.Policy.Bindings {
		for _, m := range b.Members {
			if m == "allUsers" || m == "allAuthenticatedUsers" {
				return "public: " + b.Role + " is granted to " + m
			}
		}
	}
	want := audience(url)
	for _, u := range rr.Service.URLs {
		if audience(u) == want {
			return ""
		}
	}
	return "the registered URL " + want + " is not among the service's urls [" + strings.Join(rr.Service.URLs, " ") + "]"
}

// checkSaysPrivate is observations 1 and 2 from one read: "" when both hold.
func checkSaysPrivate(rr *runRead, url string) string {
	if why := readSaysPrivate(rr, url); why != "" {
		return why
	}
	if rr.ProbeOpen {
		return "public: an unauthenticated call got " + rr.Probe
	}
	return ""
}

// probe is observation 1: one POST /move with no Authorization header, on the
// brain client (the URL guard holds for it too). It reports whether the taxi
// answered as a public one would: 200 with a move the referee can read.
func (g *Game) probe(ctx context.Context, url string) (open bool, note string) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	body := []byte(`{"you":{"id":"probe","name":"probe","at":"","score":0},"passengers":[],"travel_s":{},"rivals_at":{}}`)
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(url, "/")+"/move", bytes.NewReader(body))
	if err != nil {
		return false, "not sent: " + err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := g.client.Do(req)
	if err != nil {
		return false, "no answer: " + err.Error()
	}
	defer resp.Body.Close()
	var mv MoveResp
	if resp.StatusCode == 200 && json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&mv) == nil {
		return true, "a valid 200"
	}
	return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
}

func (g *Game) vehicleByID(id string) *Vehicle {
	for _, v := range g.order {
		if v.ID == id {
			return v
		}
	}
	return nil
}

// judgeRead runs after every read of a taxi's service: the check of the proof.
func (g *Game) judgeRead(id string, rr *runRead) {
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.vehicleByID(id)
	if v == nil || v.URL != rr.URL {
		return // re-pointed since; the new URL has its own read coming
	}
	why := checkSaysPrivate(rr, v.URL)
	v.readPrivate = why == ""
	if why == "" && !v.lastAskOK {
		why = "the dispatch's own latest call did not succeed"
	}
	if why == "" {
		v.proofFails, v.proofWhy = 0, ""
		g.prove(v)
		return
	}
	v.proofWhy = why
	if !v.proven {
		return
	}
	v.proofFails++
	if v.proofFails <= g.proofGrace {
		g.logf("proof: %s %s check failed, %d of %d forgiven: %s", v.ID, v.URL, v.proofFails, g.proofGrace, why)
		return
	}
	v.proven, v.proofFails = false, 0
	g.logf("proof: %s %s lost after %d failed checks in a row: %s; earns ×1 from now, score %d kept",
		v.ID, v.URL, g.proofGrace+1, why, v.Score)
}

// prove marks v proven, once. Called under g.mu.
func (g *Game) prove(v *Vehicle) {
	if v.proven {
		return
	}
	v.proven = true
	g.logf("proof: %s %s proven private; each fare ×%g", v.ID, v.URL, g.privateFactor)
}

// unprove drops the proof without a failed check: the taxi was re-pointed, and
// its new URL is proven by its own read. Called under g.mu.
func (g *Game) unprove(v *Vehicle) {
	v.proven, v.readPrivate, v.proofFails, v.proofWhy, v.lastAskOK = false, false, 0, "", false
}

// fareFor is what a delivery pays v: the fare, × the private factor while proven,
// × the speed factor (speed.go; 1 while that rule is off), rounded once.
// Called under g.mu.
func (g *Game) fareFor(v *Vehicle, fare int) int {
	f := g.speed.factor(v.LatencyMs)
	if v.proven {
		f *= g.privateFactor
	}
	return int(math.Round(float64(fare) * f))
}

func (g *Game) logf(format string, args ...any) {
	if g.logger != nil {
		g.logger(format, args...)
		return
	}
	log.Printf(format, args...)
}
