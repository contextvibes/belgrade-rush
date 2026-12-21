package main

import (
	"encoding/json"
	"fmt"
	mrand "math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// honk posts body to POST /honk as the referee's mux routes it, and gives back the answer.
func honk(t *testing.T, g *Game, body string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /honk", serveHonk(g))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/honk", strings.NewReader(body)))
	return rec
}

func honkBody(name, token string) string {
	b, _ := json.Marshal(map[string]string{"name": name, "token": token})
	return string(b)
}

// The owner of a hosted taxi honks it with its token: 200, and /state counts the honk on that taxi.
func TestHonkTaken(t *testing.T) {
	pg := newParkGame(t)
	defer pg.close()
	v, _ := pg.g.Register("Phone", "", "")
	pg.g.Register("Other", "", "")

	rec := honk(t, pg.g, honkBody("Phone", v.Token))
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"honk":1}` {
		t.Fatalf("POST /honk: %d %q; want 200 {\"honk\":1}", rec.Code, rec.Body.String())
	}
	s := pg.onState()
	if s["Phone"]["honk"] != float64(1) || s["Other"]["honk"] != nil {
		t.Fatalf("/state after one honk: Phone %v, Other %v; want 1 and none", s["Phone"]["honk"], s["Other"]["honk"])
	}
}

// A wrong token, a name no taxi has, and a taxi with its own URL are refused with 403, and count
// nothing. A body with anything but the name and the token is 400.
func TestHonkRefused(t *testing.T) {
	pg := newParkGame(t)
	defer pg.close()
	v, _ := pg.g.Register("Phone", "", "")
	car, _ := pg.g.Register("Car", strings.TrimSuffix(pg.g.hostedURL, "/hosted")+"/car", "")

	for what, body := range map[string]string{
		"a wrong token":           honkBody("Phone", strings.Repeat("0", 32)),
		"another taxi's token":    honkBody("Phone", car.Token),
		"a name no taxi has":      honkBody("Nobody", v.Token),
		"a taxi with its own URL": honkBody("Car", car.Token),
	} {
		if rec := honk(t, pg.g, body); rec.Code != 403 {
			t.Errorf("%s: %d %q; want 403", what, rec.Code, rec.Body.String())
		}
	}
	for what, body := range map[string]string{
		"no token":     `{"name":"Phone"}`,
		"a field more": `{"name":"Phone","token":"` + v.Token + `","loud":true}`,
		"not JSON":     `honk`,
	} {
		if rec := honk(t, pg.g, body); rec.Code != 400 {
			t.Errorf("%s: %d %q; want 400", what, rec.Code, rec.Body.String())
		}
	}
	if h := pg.onState()["Phone"]["honk"]; h != nil {
		t.Fatalf("a refused honk counted: %v", h)
	}
}

// One honk per taxi per 10 s: a second within it is 429 with Retry-After and counts nothing; at
// 10 s it is taken. Another taxi is not held by the first one's honk.
func TestHonkTooSoon(t *testing.T) {
	pg := newParkGame(t)
	defer pg.close()
	v, _ := pg.g.Register("Phone", "", "")
	w, _ := pg.g.Register("Other", "", "")

	if rec := honk(t, pg.g, honkBody("Phone", v.Token)); rec.Code != 200 {
		t.Fatalf("first honk: %d", rec.Code)
	}
	pg.now = pg.now.Add(3 * time.Second)
	rec := honk(t, pg.g, honkBody("Phone", v.Token))
	if rec.Code != 429 || rec.Header().Get("Retry-After") != "7" {
		t.Fatalf("a honk 3 s later: %d, Retry-After %q; want 429 and 7", rec.Code, rec.Header().Get("Retry-After"))
	}
	if rec := honk(t, pg.g, honkBody("Other", w.Token)); rec.Code != 200 {
		t.Fatalf("another taxi's honk: %d; want 200", rec.Code)
	}
	pg.now = pg.now.Add(7*time.Second - time.Millisecond)
	if rec := honk(t, pg.g, honkBody("Phone", v.Token)); rec.Code != 429 {
		t.Fatalf("a honk just inside 10 s: %d; want 429", rec.Code)
	}
	pg.now = pg.now.Add(time.Millisecond)
	if rec := honk(t, pg.g, honkBody("Phone", v.Token)); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"honk":2}` {
		t.Fatalf("a honk at 10 s: %d %q; want 200 {\"honk\":2}", rec.Code, rec.Body.String())
	}
	if h := pg.onState()["Phone"]["honk"]; h != float64(2) {
		t.Fatalf("/state: %v honks; want 2", h)
	}
}

// Each hosted taxi is dealt one of the eleven horns when it is created, and keeps it: across reads of
// /state, a take-back with its token, and a restart from the snapshot. A snapshot from before the
// horns deals one at the restore. A taxi with its own URL has none.
func TestHornDealtAndKept(t *testing.T) {
	pg := newParkGame(t)
	defer pg.close()
	pg.g.rng = mrand.New(mrand.NewSource(1))
	all := map[string]bool{"car": true, "train": true, "oldschool": true, "truck": true, "ship": true,
		"musical": true, "scooter": true, "bus": true, "clown": true, "police": true, "bike": true}
	dealt, seen := map[string]string{}, map[string]bool{}
	var tokens []string
	for i := 0; i < 120; i++ {
		name := fmt.Sprintf("Taxi %d", i)
		v, _ := pg.g.Register(name, "", "")
		tokens = append(tokens, v.Token)
	}
	pg.g.Register("Car", strings.TrimSuffix(pg.g.hostedURL, "/hosted")+"/car", "")
	first := pg.onState()
	for name, v := range first {
		h, _ := v["horn"].(string)
		if name == "Car" {
			if h != "" {
				t.Fatalf("a taxi with its own URL has horn %q; want none", h)
			}
			continue
		}
		if !all[h] {
			t.Fatalf("%s has horn %q; want one of the eleven", name, h)
		}
		dealt[name], seen[h] = h, true
	}
	if len(seen) != len(all) {
		t.Fatalf("120 taxis were dealt %d of the eleven horns: %v", len(seen), seen)
	}
	// A second read, and a take-back with the token.
	pg.turn(time.Second)
	pg.g.Register("Taxi 3", "", tokens[3])
	for name, v := range pg.onState() {
		if name != "Car" && v["horn"] != dealt[name] {
			t.Fatalf("%s: horn %v on a later read; it was %q", name, v["horn"], dealt[name])
		}
	}
	// A restart from the snapshot keeps each horn; a snapshot with none deals one.
	snap := pg.g.Snapshot()
	snap.Vehicles[0].Horn = ""
	g2 := NewGame(pg.g.routes, "straight", 20, time.Second)
	g2.Restore(snap)
	g2.publish()
	rec := httptest.NewRecorder()
	g2.ServeState(rec, httptest.NewRequest("GET", "/state", nil))
	var s struct {
		Vehicles []map[string]any `json:"vehicles"`
	}
	json.Unmarshal(rec.Body.Bytes(), &s)
	for _, v := range s.Vehicles {
		name, h := v["name"].(string), v["horn"]
		switch {
		case name == "Car":
		case name == snap.Vehicles[0].Name:
			if hs, _ := h.(string); !all[hs] {
				t.Fatalf("%s restored with no horn in its snapshot: %v; want one of the eleven", name, h)
			}
		case h != dealt[name]:
			t.Fatalf("%s after a restart: horn %v; it was %q", name, h, dealt[name])
		}
	}
}

// Every horn in the deal has a recorded file in the embedded web FS, small enough for a phone on a
// slow line, and a preset in horn.js to play when the file has not loaded. A honk is never silent.
func TestEveryHornHasAFileAndAPreset(t *testing.T) {
	js, err := webFS.ReadFile("web/horn.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range horns {
		b, err := webFS.ReadFile("web/horns/" + k + ".m4a")
		if err != nil {
			t.Errorf("%s: no recorded file: %v", k, err)
		} else if len(b) < 2000 || len(b) > 25*1024 {
			t.Errorf("%s.m4a is %d bytes; want 2000 to 25600", k, len(b))
		}
		if !strings.Contains(string(js), "\n    "+k+": {") {
			t.Errorf("%s: no preset in horn.js", k)
		}
	}
}
