package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func privateRead(url string) *runRead {
	var s runService
	if err := json.Unmarshal([]byte(taxiServiceJSON), &s); err != nil {
		panic(err)
	}
	var p iamPolicy
	if err := json.Unmarshal([]byte(taxiPolicyJSON), &p); err != nil {
		panic(err)
	}
	return &runRead{URL: url, Name: taxiName, Service: &s, Policy: &p, Probe: "HTTP 403"}
}

// TestProofReadShapes: each shape of read, and the probe, gives the verdict the design's § 4 asks for.
func TestProofReadShapes(t *testing.T) {
	cases := []struct {
		name string
		edit func(*runRead)
		want string // "" for private, else a part of why not
	}{
		{"private", func(*runRead) {}, ""},
		{"public by flag", func(r *runRead) { r.Service.InvokerIamDisabled = true }, "invokerIamDisabled is true"},
		{"public by allUsers", func(r *runRead) {
			r.Policy.Bindings = append(r.Policy.Bindings, iamBinding{"roles/run.invoker", []string{"allUsers"}})
		}, "roles/run.invoker is granted to allUsers"},
		{"public by allAuthenticatedUsers, any role", func(r *runRead) {
			r.Policy.Bindings = append(r.Policy.Bindings, iamBinding{"roles/run.servicesInvoker", []string{"user:a@example.com", "allAuthenticatedUsers"}})
		}, "roles/run.servicesInvoker is granted to allAuthenticatedUsers"},
		{"URL not in urls[]", func(r *runRead) { r.Service.URLs = []string{"https://other-000000000000.europe-west4.run.app"} }, "is not among the service's urls"},
		{"not read", func(r *runRead) {
			r.Service, r.Policy, r.Err, r.Refused = nil, nil, "services.get: HTTP 403: PERMISSION_DENIED", true
		}, "service not read"},
		{"probe answered", func(r *runRead) { r.ProbeOpen, r.Probe = true, "a valid 200" }, "an unauthenticated call got a valid 200"},
	}
	for _, c := range cases {
		rr := privateRead(taxiURL)
		c.edit(rr)
		got := checkSaysPrivate(rr, taxiURL)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q; want %q", c.name, got, c.want)
		} else {
			t.Logf("%-42s → %q", c.name, got)
		}
	}
}

// proofRig is a game wired to stand-ins for everything the proof touches: the
// metadata server (ID tokens), the Cloud Run Admin API, and the taxi itself.
// public turns the taxi public the way --no-invoker-iam-check does: the read
// shows the flag and the taxi answers anyone.
type proofRig struct {
	g     *Game
	api   *fakeRunAPI
	now   time.Time
	lines []string
	mu    sync.Mutex
	pub   bool
}

func (p *proofRig) setPublic(on bool) {
	p.mu.Lock()
	p.pub = on
	p.mu.Unlock()
}

func newProofRig(t *testing.T) *proofRig {
	p := &proofRig{now: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)}
	meta := newFakeMetadata(t, time.Now().Add(time.Hour))
	token := "Bearer " + fakeJWT(taxiURL, 1, meta.exp)
	taxi := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		pub := p.pub
		p.mu.Unlock()
		if !pub && r.Header.Get("Authorization") != token {
			http.Error(w, "forbidden", 403) // Cloud Run's invoker check
			return
		}
		fmt.Fprint(w, `{"action":"wait"}`)
	}))
	t.Cleanup(taxi.Close)
	p.api = newFakeRunAPI(t, true)
	p.api.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.api.mu.Lock()
		p.api.calls++
		p.api.mu.Unlock()
		p.mu.Lock()
		pub := p.pub
		p.mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, ":getIamPolicy"):
			fmt.Fprint(w, taxiPolicyJSON)
		case pub:
			fmt.Fprint(w, strings.Replace(taxiServiceJSON, `"ingress"`, `"invokerIamDisabled":true,"ingress"`, 1))
		default:
			fmt.Fprint(w, taxiServiceJSON)
		}
	})
	routes, _ := loadRoutes("", t.TempDir()+"/routes.json", time.Hour)
	p.g = NewGame(routes, "straight", 20, 2*time.Second)
	p.g.ids = newIDTokens(meta.srv.URL)
	p.g.ids.logf = func(string, ...any) {}
	p.g.client = clientTo(t, map[string]*httptest.Server{"taxi-000000000000.europe-west4.run.app": taxi})
	p.g.runs = p.g.wire(testReader(p.api, defaultReadEvery, &p.now, &p.lines))
	p.g.logger = func(f string, a ...any) {
		p.mu.Lock()
		p.lines = append(p.lines, fmt.Sprintf(f, a...))
		p.mu.Unlock()
	}
	return p
}

// check runs the reads that are due, the way the read loop does.
func (p *proofRig) check() {
	for _, j := range p.g.runs.due() {
		p.g.runs.do(context.Background(), j)
	}
}

// deliver drops a passenger of the given fare through step, and returns what
// the delivery added to the score.
func (p *proofRig) deliver(v *Vehicle, fare int) int {
	p.g.mu.Lock()
	before := v.Score
	v.Carrying = &Passenger{ID: "p", Fare: fare}
	v.To, v.Arrive, v.lastAsk = landmarks[1].ID, time.Now().Add(-time.Second), time.Now()
	p.g.mu.Unlock()
	p.g.step()
	p.g.mu.Lock()
	defer p.g.mu.Unlock()
	return v.Score - before
}

func (p *proofRig) state(v *Vehicle) (bool, int) {
	p.g.mu.Lock()
	defer p.g.mu.Unlock()
	return v.proven, v.Score
}

// TestProofEarnsTheFactor: a private taxi, called with the referee's identity,
// read as private and refusing the probe, earns each fare × 1.5. Turned public
// (invokerIamDisabled), its first failed check is forgiven, the second stops
// the factor and keeps the score; made private again, the next check restores it.
func TestProofEarnsTheFactor(t *testing.T) {
	p := newProofRig(t)
	v, err := p.g.Register("Private", taxiURL, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := p.deliver(v, 10); got != 10 {
		t.Fatalf("before any proof: a fare of 10 paid %d; want 10", got)
	}
	p.g.ask(v, v.URL, []byte(`{}`)) // the referee's own call, with its token
	p.check()
	if proven, _ := p.state(v); !proven {
		t.Fatalf("private taxi not proven; log %q", p.lines)
	}
	if got := p.deliver(v, 10); got != 15 {
		t.Fatalf("proven: a fare of 10 paid %d; want 15", got)
	}

	p.setPublic(true) // gcloud run services update --no-invoker-iam-check
	p.now = p.now.Add(defaultReadEvery)
	p.check()
	if proven, _ := p.state(v); !proven {
		t.Fatalf("first failed check: proof lost; want it forgiven (a grace of 1)")
	}
	if got := p.deliver(v, 10); got != 15 {
		t.Fatalf("inside the grace: a fare of 10 paid %d; want 15", got)
	}
	p.now = p.now.Add(defaultReadEvery)
	p.check()
	proven, score := p.state(v)
	if proven {
		t.Fatalf("second failed check: still proven; want lost")
	}
	if score != 40 {
		t.Fatalf("score after losing the proof %d; want 40 kept (10 + 15 + 15)", score)
	}
	if got := p.deliver(v, 10); got != 10 {
		t.Fatalf("proof lost: a fare of 10 paid %d; want 10", got)
	}

	p.setPublic(false)
	p.now = p.now.Add(defaultReadEvery)
	p.check()
	if proven, _ := p.state(v); !proven {
		t.Fatalf("private again: not proven after a passing check")
	}
	if got := p.deliver(v, 10); got != 15 {
		t.Fatalf("proven again: a fare of 10 paid %d; want 15", got)
	}
	for _, l := range p.lines {
		if strings.HasPrefix(l, "proof:") {
			t.Log(l)
		}
	}
}

// TestProofNeedsAllThree: the read alone is not enough. A taxi whose probe is
// answered, or whose own call fails, is not proven; a re-point drops the proof
// until the new URL is checked; a restart proves nobody until checked again.
func TestProofNeedsAllThree(t *testing.T) {
	p := newProofRig(t)
	v, _ := p.g.Register("Private", taxiURL, "")
	p.check() // read and probe pass, but no call has been made yet
	if proven, _ := p.state(v); proven {
		t.Fatal("proven before the referee's own call succeeded")
	}
	p.g.ask(v, v.URL, []byte(`{}`)) // the own call comes in: now proven
	if proven, _ := p.state(v); !proven {
		t.Fatalf("not proven once the own call succeeded; log %q", p.lines)
	}

	// The taxi's URL re-registered with its token: the proof is dropped at once.
	p.g.Register("Private", "https://taxi-000000000000.europe-west4.run.app/", v.Token)
	if proven, _ := p.state(v); proven {
		t.Fatal("still proven after a re-point; want the new URL checked first")
	}

	// A restart: the proof is not in the snapshot.
	g2 := NewGame(nil, "straight", 20, time.Second)
	g2.Restore(p.g.Snapshot())
	for _, w := range g2.order {
		if w.proven {
			t.Fatalf("%s proven straight after a restore", w.Name)
		}
	}

	// A taxi that answers the unauthenticated probe is never proven.
	q := newProofRig(t)
	q.setPublic(true)
	w, _ := q.g.Register("Public", taxiURL, "")
	q.g.ask(w, w.URL, []byte(`{}`))
	q.check()
	if proven, _ := q.state(w); proven {
		t.Fatal("public taxi proven")
	}
	q.g.mu.Lock()
	why := w.proofWhy
	q.g.mu.Unlock()
	t.Logf("public taxi: %s", why)

	// A hosted taxi is never read, so never proven.
	h, _ := q.g.Register("Hosted", "", "")
	if got := q.deliver(h, 10); got != 10 {
		t.Fatalf("hosted: a fare of 10 paid %d; want 10", got)
	}
}
