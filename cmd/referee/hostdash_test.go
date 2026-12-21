package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func getDash(g *Game, name string) (int, string) {
	rec := httptest.NewRecorder()
	g.ServeHostedDash(rec, httptest.NewRequest("GET", "/dash?name="+url.QueryEscape(name), nil))
	return rec.Code, rec.Body.String()
}

// hostedService answers every /move with answer, and counts the calls.
func hostedService(t *testing.T, status int, answer string) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if status != 200 {
			http.Error(w, "down", status)
			return
		}
		w.Write([]byte(answer))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

// askTurns runs n turns in which v is asked, without the second between asks a real game waits.
func askTurns(t *testing.T, g *Game, v *Vehicle, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		g.mu.Lock()
		before := v.Asks
		v.lastAsk = time.Time{}
		g.mu.Unlock()
		g.step()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			g.mu.Lock()
			done := v.Asks > before && !v.pending
			g.mu.Unlock()
			if done {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("turn %d: the taxi was not asked", i)
			}
		}
	}
}

// TestHostedDashKeepsTheLatestAsks: a hosted taxi's dashboard lists the referee's latest asks to it,
// the newest first, with where it stood, how many waited and what it answered; it keeps the last
// hostedAsks of them and counts them all. It has no running cost.
func TestHostedDashKeepsTheLatestAsks(t *testing.T) {
	srv, _ := hostedService(t, 200, `{"action":"wait"}`)
	g := dashGame(t)
	g.hostedURL = srv.URL
	v, _ := g.Register("Hosted Hare", "", "")
	askTurns(t, g, v, hostedAsks+3)
	g.publish()
	code, body := getDash(g, "Hosted Hare")
	if code != 200 {
		t.Fatalf("GET /dash: %d %s", code, body)
	}
	var d hostedDash
	if err := json.Unmarshal([]byte(body), &d); err != nil {
		t.Fatal(err)
	}
	if d.Asked != hostedAsks+3 || len(d.Asks) != hostedAsks {
		t.Fatalf("asked %d, kept %d; want %d and %d", d.Asked, len(d.Asks), hostedAsks+3, hostedAsks)
	}
	for i, a := range d.Asks {
		if a.Answer.Action != "wait" || a.Landmark != v.At || a.Passengers == 0 || a.Missed != "" {
			t.Fatalf("ask %d: %+v", i, a)
		}
		if i > 0 && a.At.After(d.Asks[i-1].At) {
			t.Fatalf("asks not newest first: %v after %v", a.At, d.Asks[i-1].At)
		}
	}
	if d.Name != "Hosted Hare" || d.Strategy != "greedy" || d.Place != 1 || d.Of != 1 || d.Horn == "" {
		t.Fatalf("row: %+v", d)
	}
	if strings.Contains(body, "cost") {
		t.Errorf("a hosted taxi's dashboard carries a cost: %s", body)
	}
}

// TestHostedDashShowsMissedAnswers: an ask the hosted service answered with 503 is listed with its
// reason, and counted by it, as an own car's dashboard does.
func TestHostedDashShowsMissedAnswers(t *testing.T) {
	srv, _ := hostedService(t, 503, "")
	g := dashGame(t)
	g.hostedURL = srv.URL
	v, _ := g.Register("Sleepy Seal", "", "")
	askTurns(t, g, v, 2)
	g.publish()
	_, body := getDash(g, "Sleepy Seal")
	var d hostedDash
	json.Unmarshal([]byte(body), &d)
	if d.Missed != 2 || d.Why["http_503"] != 2 || len(d.Asks) != 2 || d.Asks[0].Missed != "http_503" || d.Asks[0].Answer.Action != "" {
		t.Fatalf("missed answers: %s", body)
	}
	if len(d.Recent) != 2 || d.Recent[1].Kind != "missed" {
		t.Fatalf("recent: %+v", d.Recent)
	}
}

// TestHostedDashAddsNoCallToTheHostedService: the hosted service is called once a turn per taxi, as
// before; reading the dashboard calls it never.
func TestHostedDashAddsNoCallToTheHostedService(t *testing.T) {
	srv, calls := hostedService(t, 200, `{"action":"wait"}`)
	g := dashGame(t)
	g.hostedURL = srv.URL
	v, _ := g.Register("Quiet Quail", "", "")
	askTurns(t, g, v, 4)
	g.publish()
	if calls.Load() != 4 {
		t.Fatalf("4 turns made %d calls to the hosted service", calls.Load())
	}
	for i := 0; i < 50; i++ {
		if code, _ := getDash(g, "Quiet Quail"); code != 200 {
			t.Fatalf("GET /dash: %d", code)
		}
	}
	if calls.Load() != 4 {
		t.Fatalf("50 dashboard reads made %d more calls to the hosted service", calls.Load()-4)
	}
}

// TestHostedDashPlaceInItsClass: the place is the card's, among the hosted taxis only; a taxi with
// its own URL has its own dashboard, so /dash does not answer for it, nor for an unknown name.
func TestHostedDashPlaceInItsClass(t *testing.T) {
	g := cardGame(t)
	for name, want := range map[string][2]int{"Bo": {1, 3}, "Cy": {2, 3}, "Ana": {3, 3}} {
		code, body := getDash(g, name)
		var d hostedDash
		json.Unmarshal([]byte(body), &d)
		if code != 200 || d.Place != want[0] || d.Of != want[1] {
			t.Errorf("%s: %d place %d of %d; want %d of %d (%s)", name, code, d.Place, d.Of, want[0], want[1], body)
		}
	}
	for _, name := range []string{"Own", "Nobody"} {
		if code, _ := getDash(g, name); code != 404 {
			t.Errorf("GET /dash?name=%s: %d, want 404", name, code)
		}
	}
}

// TestOwnCarKeepsNoAsks: the referee keeps asks for a hosted taxi only; a car with its own URL keeps
// its own (internal/brain/dash.go).
func TestOwnCarKeepsNoAsks(t *testing.T) {
	srv, _ := hostedService(t, 200, `{"action":"wait"}`)
	g := dashGame(t)
	v, _ := g.Register("Own Owl", srv.URL, "")
	askTurns(t, g, v, 3)
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(v.asks) != 0 {
		t.Fatalf("an own car keeps %d asks on the referee", len(v.asks))
	}
}

// TestHostedDashIsSmall: at 120 taxis, a full dashboard read is a few kB, against /state's 40 kB,
// and does not grow with the room.
func TestHostedDashIsSmall(t *testing.T) {
	srv, _ := hostedService(t, 200, `{"action":"wait"}`)
	g := dashGame(t)
	g.hostedURL = srv.URL
	for i := 0; i < 119; i++ {
		g.Register(fmt.Sprintf("Taxi %03d", i), "", "")
	}
	v, _ := g.Register("Full Fox", "", "")
	g.mu.Lock()
	for i := 0; i < dashRecent; i++ {
		v.noteMissed("timeout", time.Now())
	}
	for i := 0; i < hostedAsks; i++ {
		v.noteAsk(hostedAsk{At: time.Now(), Landmark: "kalemegdan-fortress", Passengers: 84,
			Answer: MoveResp{Action: "pickup", Passenger: "p12345"}, Ms: 123.45})
	}
	g.mu.Unlock()
	g.publish()
	code, body := getDash(g, "Full Fox")
	if code != 200 || !strings.Contains(body, `"of":120`) {
		t.Fatalf("GET /dash: %d %s", code, body)
	}
	if len(body) > 3000 {
		t.Errorf("a full dashboard read is %d B, want at most 3000", len(body))
	}
	t.Logf("at 120 taxis: a full /dash read %d B", len(body))
}
