package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/contextvibes/belgrade-rush/internal/brain"
)

// POST /settings: the token and the strategy, nothing
// else. 200 changes the strategy, and the taxi's next move is asked with it; a wrong token is 403
// and changes nothing; an unknown field or value is 400; the strategy survives a restart.
func TestSettingsEndpoint(t *testing.T) {
	hosted := &recorder{seen: map[string][]string{}, next: brain.Hosted()}
	hs := httptest.NewServer(hosted)
	defer hs.Close()
	routes, _ := loadRoutes("", t.TempDir()+"/routes.json", time.Hour)
	g := NewGame(routes, "straight", 20, time.Second)
	g.client = brainClient(dialRule(true))
	g.hostedURL = hs.URL
	phone, _ := g.Register("Phone", "", "")
	own := httptest.NewServer(brain.Car(brain.Greedy)) // a taxi with its own URL
	defer own.Close()
	car, _ := g.Register("Car", own.URL, "")
	h := serveSettings(g)
	post := func(body string) (int, string) {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest("POST", "/settings", strings.NewReader(body)))
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}
	strategy := func() string {
		g.mu.Lock()
		defer g.mu.Unlock()
		return phone.Settings.Strategy
	}

	for _, c := range []struct {
		why, body string
		code      int
	}{
		{"a wrong token", `{"token":"00000000000000000000000000000000","strategy":"nearest"}`, 403},
		{"no token", `{"strategy":"nearest"}`, 400},
		{"an unknown field", `{"token":"` + phone.Token + `","strategy":"nearest","speed":2}`, 400},
		{"a name beside the token", `{"token":"` + phone.Token + `","strategy":"nearest","name":"Phone"}`, 400},
		{"an unknown strategy", `{"token":"` + phone.Token + `","strategy":"teleport"}`, 400},
		{"no strategy", `{"token":"` + phone.Token + `"}`, 400},
		{"not JSON", `strategy=nearest`, 400},
		{"a taxi with its own URL", `{"token":"` + car.Token + `","strategy":"nearest"}`, 400},
	} {
		if code, msg := post(c.body); code != c.code || strategy() != brain.Greedy {
			t.Errorf("%s: %d %q, strategy now %q; want %d and greedy kept", c.why, code, msg, strategy(), c.code)
		}
	}

	// Turns before the change carry greedy; then 200, and the next turn carries nearest.
	turn := func() {
		g.mu.Lock()
		phone.lastAsk = time.Time{}
		if phone.To != "" {
			phone.Arrive = time.Now() // on the road: it arrives at this step, then is asked
		}
		g.mu.Unlock()
		g.step()
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			g.mu.Lock()
			busy := phone.pending
			g.mu.Unlock()
			if !busy {
				return
			}
		}
	}
	path := "/t/" + phone.ID + "/move"
	turn()
	before := len(hosted.strategies(path))
	if code, msg := post(`{"token":"` + phone.Token + `","strategy":"nearest"}`); code != 200 || msg != `{"strategy":"nearest"}` {
		t.Fatalf("the right token and a known strategy: %d %q; want 200", code, msg)
	}
	for i := 0; i < 3; i++ {
		turn()
	}
	got := hosted.strategies(path)
	t.Logf("turns asked: %v (the change after turn %d)", got, before)
	if before == 0 || got[before-1] != brain.Greedy {
		t.Fatalf("before the change: %v; want greedy", got[:before])
	}
	if len(got) <= before || got[before] != brain.Nearest {
		t.Fatalf("the next turn after the change carried %v; want %q", got[before:], brain.Nearest)
	}
	// The page reads the strategy back from /state.
	for _, v := range g.State().Vehicles {
		if want := map[string]string{"Phone": brain.Nearest, "Car": ""}[v.Name]; v.Strategy != want {
			t.Errorf("%s: strategy %q on /state; want %q", v.Name, v.Strategy, want)
		}
	}

	// A restart keeps it.
	g2 := NewGame(routes, "straight", 20, time.Second)
	g2.Restore(g.Snapshot())
	if got := g2.vehicles["Phone"].Settings.Strategy; got != brain.Nearest {
		t.Fatalf("after a restart the strategy is %q; want %q", got, brain.Nearest)
	}
}
