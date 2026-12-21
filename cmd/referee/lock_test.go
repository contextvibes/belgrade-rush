package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestStateCarriesTheLock: /state marks a taxi private while it is proven, and
// not once the proof is lost, and carries the factor the board's footer names
// . The page's half is e2e/tests/lock.spec.js.
func TestStateCarriesTheLock(t *testing.T) {
	p := newProofRig(t)
	v, _ := p.g.Register("Private", taxiURL, "")
	p.g.Register("Hosted", "", "")
	private := func() map[string]bool {
		out := map[string]bool{}
		for _, vs := range p.g.State().Vehicles {
			out[vs.Name] = vs.Private
		}
		return out
	}
	if got := private(); got["Private"] || got["Hosted"] {
		t.Fatalf("before any proof: %v; want no lock", got)
	}
	p.g.ask(v, v.URL, []byte(`{}`))
	p.check()
	if got := private(); !got["Private"] || got["Hosted"] {
		t.Fatalf("proven: %v; want the lock on Private only", got)
	}
	b, _ := json.Marshal(p.g.State())
	if !strings.Contains(string(b), `"private":true`) || !strings.Contains(string(b), `"private_factor":1.5`) {
		t.Fatalf("/state JSON lacks the lock or the factor: %.300s", b)
	}
	p.setPublic(true)
	for i := 0; i < 2; i++ { // a grace of 1: the second failed check loses the proof
		p.now = p.now.Add(defaultReadEvery)
		p.check()
	}
	if got := private(); got["Private"] {
		t.Fatalf("proof lost: %v; want the lock gone", got)
	}
	t.Logf("lock on while proven, off after two failed checks; /state carries \"private\":true and \"private_factor\":1.5")
}
