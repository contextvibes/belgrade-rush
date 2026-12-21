package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// parkGame is a game on a clock the test moves, with a hosted service and a car of its own that
// both answer wait, so every taxi stays idle and is asked each turn.
type parkGame struct {
	t     *testing.T
	g     *Game
	now   time.Time
	mu    sync.Mutex
	asked map[string]int // /move calls by path
	close func()
}

func newParkGame(t *testing.T) *parkGame {
	pg := &parkGame{t: t, now: time.Date(2026, 12, 5, 11, 30, 0, 0, time.UTC), asked: map[string]int{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pg.mu.Lock()
		pg.asked[r.URL.Path]++
		pg.mu.Unlock()
		w.Write([]byte(`{"action":"wait"}`))
	}))
	pg.close = srv.Close
	routes, _ := loadRoutes("", t.TempDir()+"/routes.json", time.Hour)
	pg.g = NewGame(routes, "straight", 20, time.Second)
	pg.g.client = brainClient(dialRule(true))
	pg.g.hostedURL = srv.URL + "/hosted"
	pg.g.clock = func() time.Time { return pg.now }
	return pg
}

// turn moves the clock on by d and runs one step, waiting for every answer.
func (pg *parkGame) turn(d time.Duration) {
	pg.now = pg.now.Add(d)
	pg.g.mu.Lock()
	for _, v := range pg.g.order {
		v.lastAsk = time.Time{}
	}
	pg.g.mu.Unlock()
	pg.g.step()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		busy := false
		pg.g.mu.Lock()
		for _, v := range pg.g.order {
			busy = busy || v.pending
		}
		pg.g.mu.Unlock()
		if !busy {
			return
		}
	}
	pg.t.Fatal("a turn's answers did not come")
}

func (pg *parkGame) asks(v *Vehicle) int {
	pg.g.mu.Lock()
	defer pg.g.mu.Unlock()
	return v.Asks
}

// onState reads /state as a page does: each taxi by name.
func (pg *parkGame) onState() map[string]map[string]any {
	pg.g.publish()
	rec := httptest.NewRecorder()
	pg.g.ServeState(rec, httptest.NewRequest("GET", "/state", nil))
	var s struct {
		Vehicles []map[string]any `json:"vehicles"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		pg.t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, v := range s.Vehicles {
		out[v["name"].(string)] = v
	}
	return out
}

// A hosted taxi with no signal for 5 minutes parks: not asked, marked parked on /state, its name,
// token and score kept. A wrong token does nothing; the right one brings it back. A taxi with its own
// URL never parks.
func TestHostedTaxiParksAndComesBack(t *testing.T) {
	pg := newParkGame(t)
	defer pg.close()
	g := pg.g
	phone, _ := g.Register("Phone", "", "")
	car, _ := g.Register("Car", strings.TrimSuffix(g.hostedURL, "/hosted")+"/car", "")
	g.mu.Lock()
	phone.Score, car.Score = 4321, 99
	id, token := phone.ID, phone.Token
	g.mu.Unlock()

	pg.turn(0)
	pg.turn(parkAfter - time.Second) // 4 min 59 s without a signal: still driving
	if s := pg.onState()["Phone"]; s["parked"] == true {
		t.Fatalf("parked at %s without a signal; want only from %s", parkAfter-time.Second, parkAfter)
	}
	asked := pg.asks(phone)
	pg.turn(time.Second) // 5 min: it parks at this turn, and is not asked
	pg.turn(time.Minute)
	pg.turn(time.Hour)
	if got := pg.asks(phone); got != asked {
		t.Fatalf("a parked taxi was asked: %d asks, %d before it parked", got, asked)
	}
	st := pg.onState()
	if p := st["Phone"]; p == nil || p["parked"] != true || p["score"] != float64(4321) || p["id"] != id {
		t.Fatalf("on /state after 5 min with no signal: %v; want it there, parked, score 4321", p)
	}
	if c := st["Car"]; c["parked"] != nil {
		t.Fatalf("a taxi with its own URL parked: %v", c)
	}
	if pg.asks(car) < 4 {
		t.Fatalf("the car with its own URL was asked %d times in 5 turns", pg.asks(car))
	}

	// A wrong token does nothing.
	if err := g.Here("Phone", strings.Repeat("0", 32)); err == nil {
		t.Fatal("a wrong token was taken")
	}
	pg.turn(time.Second)
	if pg.onState()["Phone"]["parked"] != true || pg.asks(phone) != asked {
		t.Fatal("a signal with a wrong token brought the taxi back")
	}

	// The right one brings it back, with the same name, token and score, from its next turn.
	if err := g.Here("Phone", token); err != nil {
		t.Fatal(err)
	}
	pg.turn(time.Second)
	p := pg.onState()["Phone"]
	g.mu.Lock()
	sameToken := phone.Token == token
	g.mu.Unlock()
	if p["parked"] != nil || p["score"] != float64(4321) || p["id"] != id || !sameToken || pg.asks(phone) != asked+1 {
		t.Fatalf("after the signal: %v, same token %v, asks %d; want not parked, score 4321, asked again", p, sameToken, pg.asks(phone))
	}
}

// A restart parks nobody: every hosted taxi gets a full 5 minutes from the restart, however long
// before it its last signal came. One parked before the restart stays on /state, parked, and comes
// back on a signal.
func TestRestartParksNobody(t *testing.T) {
	pg := newParkGame(t)
	defer pg.close()
	var tokens []string
	for _, n := range []string{"Ana", "Ben", "Cleo"} {
		v, _ := pg.g.Register(n, "", "")
		tokens = append(tokens, v.Token)
	}
	pg.turn(4 * time.Minute)
	pg.g.Here("Cleo", tokens[2])
	pg.turn(2 * time.Minute) // Ana and Ben park; Cleo was seen 2 min ago
	pg.g.mu.Lock()
	parked := map[string]bool{}
	for _, v := range pg.g.order {
		parked[v.Name] = v.Parked
	}
	pg.g.mu.Unlock()
	if !parked["Ana"] || !parked["Ben"] || parked["Cleo"] {
		t.Fatalf("before the restart parked %v; want Ana and Ben", parked)
	}
	pg.g.Here("Ben", tokens[1]) // Ben comes back; Ana stays parked
	snap := pg.g.Snapshot()

	// The restart, 4 min 50 s after Cleo's last signal and long after Ben's.
	pg2 := newParkGame(t)
	defer pg2.close()
	pg2.now = pg.now.Add(2*time.Minute + 50*time.Second)
	pg2.g.Restore(snap)
	pg2.turn(0)
	pg2.turn(parkAfter - time.Second)
	st := pg2.onState()
	if len(st) != 3 {
		t.Fatalf("after the restart /state lists %d taxis; want 3", len(st))
	}
	for _, n := range []string{"Ben", "Cleo"} {
		if st[n]["parked"] != nil {
			t.Errorf("%s parked within 5 minutes of the restart", n)
		}
	}
	if st["Ana"]["parked"] != true {
		t.Errorf("Ana, parked before the restart: %v; want on /state and parked", st["Ana"])
	}
	if err := pg2.g.Here("Ana", tokens[0]); err != nil {
		t.Fatal(err)
	}
	pg2.turn(time.Second)
	if pg2.onState()["Ana"]["parked"] != nil {
		t.Error("Ana did not come back on a signal after the restart")
	}
}

// POST /here: the name and the token, nothing else. 204 for the right token, 403 for a wrong one or
// an unknown name, 400 for anything else.
func TestHereEndpoint(t *testing.T) {
	pg := newParkGame(t)
	defer pg.close()
	v, _ := pg.g.Register("Phone", "", "")
	h := serveHere(pg.g)
	for _, c := range []struct {
		why, body string
		code      int
	}{
		{"the right token", `{"name":"Phone","token":"` + v.Token + `"}`, 204},
		{"a wrong token", `{"name":"Phone","token":"` + strings.Repeat("0", 32) + `"}`, 403},
		{"a name no taxi has", `{"name":"Nobody","token":"` + v.Token + `"}`, 403},
		{"no token", `{"name":"Phone"}`, 400},
		{"a field beside them", `{"name":"Phone","token":"` + v.Token + `","parked":false}`, 400},
		{"not JSON", `name=Phone`, 400},
	} {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest("POST", "/here", strings.NewReader(c.body)))
		if rec.Code != c.code {
			t.Errorf("%s: %d; want %d", c.why, rec.Code, c.code)
		}
	}
}
