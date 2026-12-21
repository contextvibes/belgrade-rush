package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/contextvibes/belgrade-rush/internal/brain"
)

func dashGame(t *testing.T) *Game {
	t.Helper()
	routes, _ := loadRoutes("", t.TempDir()+"/routes.json", time.Hour)
	g := NewGame(routes, "straight", 200, 800*time.Millisecond)
	g.client = brainClient(dialRule(true)) // the cars are on loopback
	return g
}

// TestOwnRanksAreWithinTheClass: a hosted taxi never takes a place from a taxi with its own URL,
// and a tie goes to the higher total, then to the name.
func TestOwnRanksAreWithinTheClass(t *testing.T) {
	g := dashGame(t)
	for _, n := range []string{"Amber Robin", "Brave Wren", "Calm Otter"} {
		g.Register(n, "https://"+n[:1]+".example/", "")
	}
	h, _ := g.Register("Hosted One", "", "")
	g.vehicles["Amber Robin"].Score = 10
	g.vehicles["Brave Wren"].Score = 30
	g.vehicles["Calm Otter"].Score = 10
	h.Score = 999
	g.mu.Lock()
	rank, _ := g.ownRanks()
	g.mu.Unlock()
	want := map[string]int{g.vehicles["Brave Wren"].ID: 1, g.vehicles["Amber Robin"].ID: 2, g.vehicles["Calm Otter"].ID: 3}
	if !reflect.DeepEqual(rank, want) {
		t.Fatalf("ranks %v; want %v", rank, want)
	}
}

// TestDashIsOnlyForTheTaxiWithItsOwnURL: the ask body carries the row to a taxi with its own URL,
// and a hosted taxi's body, which goes to the shared hosted service, carries none.
func TestDashIsOnlyForTheTaxiWithItsOwnURL(t *testing.T) {
	var mu sync.Mutex
	bodies := map[string]MoveReq{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in MoveReq
		json.NewDecoder(r.Body).Decode(&in)
		mu.Lock()
		bodies[r.URL.Path] = in
		mu.Unlock()
		w.Write([]byte(`{"action":"wait"}`))
	}))
	defer srv.Close()
	g := dashGame(t)
	g.hostedURL = srv.URL
	own, _ := g.Register("Own Car", srv.URL+"/own", "")
	host, _ := g.Register("Hosted Car", "", "")
	own.Score = 7
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		g.step()
		mu.Lock()
		n := len(bodies)
		mu.Unlock()
		if n == 2 {
			break
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if d := bodies["/own/move"].Dash; d == nil || d.Score != 7 || d.Rank != 1 || d.Of != 1 {
		t.Fatalf("own taxi's body: dash %+v", d)
	}
	if d := bodies["/t/"+host.ID+"/move"].Dash; d != nil {
		t.Fatalf("hosted taxi's body carries a dash: %+v", d)
	}
}

// TestDashShowsMissedAnswers: an ask the car answered with 503 is counted by its reason and listed
// as it happens; a delivery is listed with its points.
func TestDashShowsMissedAnswers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "down", 503) }))
	defer srv.Close()
	g := dashGame(t)
	v, _ := g.Register("Broken Car", srv.URL, "")
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		g.step()
		g.mu.Lock()
		n := v.why["http_503"]
		g.mu.Unlock()
		if n >= 2 {
			break
		}
	}
	g.mu.Lock()
	v.note(dashEvent{At: time.Now(), Kind: "delivery", What: "+12"})
	rank, points := g.ownRanks()
	d := g.dashFor(v, rank, points)
	g.mu.Unlock()
	if d.Why["http_503"] < 2 || d.Missed < 2 || d.Asks < 2 {
		t.Fatalf("missed answers not counted by reason: %+v", d)
	}
	last := d.Recent[len(d.Recent)-1]
	if last.Kind != "delivery" || last.What != "+12" || d.Recent[0].Kind != "missed" || d.Recent[0].What != "http_503" {
		t.Fatalf("recent events: %+v", d.Recent)
	}
}

// TestDashRecentIsCapped: the list keeps the newest dashRecent events.
func TestDashRecentIsCapped(t *testing.T) {
	v := &Vehicle{}
	for i := 0; i < dashRecent+5; i++ {
		v.noteMissed("timeout", time.Unix(int64(i), 0))
	}
	if len(v.recent) != dashRecent || v.recent[len(v.recent)-1].At.Unix() != int64(dashRecent+4) {
		t.Fatalf("kept %d events, last at %v", len(v.recent), v.recent[len(v.recent)-1].At)
	}
}

// TestDashContract: the row the referee sends is the row the stock car reads, field for field.
func TestDashContract(t *testing.T) {
	g := dashGame(t)
	g.pricing = defaultPricing()
	v, _ := g.Register("Contract Car", "https://c.example/", "")
	v.Score, v.Deliveries, v.Asks, v.Timeouts, v.CostPaid = 55, 4, 20, 2, 75
	v.price = &priceState{PerMin: 25, Band: bandNear, Readable: true}
	v.noteMissed("http_503", time.Unix(100, 0))
	v.note(dashEvent{At: time.Unix(200, 0), Kind: "delivery", What: "+9"})
	g.mu.Lock()
	rank, points := g.ownRanks()
	sent := g.dashFor(v, rank, points)
	g.mu.Unlock()
	raw, _ := json.Marshal(sent)
	var got brain.Dash
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("the car does not read a field the referee sends: %v", err)
	}
	again, _ := json.Marshal(got)
	if string(again) != string(raw) {
		t.Fatalf("the car's copy differs:\n sent %s\n  got %s", raw, again)
	}
	if got.Cost == nil || got.Cost.PerMin != 25 || got.Cost.Band != "near" || got.Score != 55 || got.Rank != 1 {
		t.Fatalf("values: %+v", got)
	}
}
