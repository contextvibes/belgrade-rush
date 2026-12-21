package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// cardGame is a game with three hosted taxis and one own car, their scores set by hand.
func cardGame(t *testing.T) *Game {
	t.Helper()
	g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	for _, n := range []string{"Ana", "Bo", "Cy"} {
		if _, err := g.Register(n, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := g.Register("Own", "https://own.example", ""); err != nil {
		t.Fatal(err)
	}
	g.mu.Lock()
	for _, v := range g.order {
		v.Score = map[string]int{"Ana": 10, "Bo": 30, "Cy": 20, "Own": 99}[v.Name]
	}
	g.mu.Unlock()
	g.publish()
	return g
}

func getCard(g *Game, name string) (int, string) {
	rec := httptest.NewRecorder()
	g.ServeCard(rec, httptest.NewRequest("GET", "/card?name="+url.QueryEscape(name), nil))
	return rec.Code, rec.Body.String()
}

// TestCardPlaceInItsClass: the card ranks a hosted taxi among the hosted taxis only (the own car's
// 99 does not count), by score; a parked taxi is off the others' count but keeps its own place;
// an unknown name is 404.
func TestCardPlaceInItsClass(t *testing.T) {
	g := cardGame(t)
	want := map[string]cardView{
		"Bo":  {Class: "hosted", Score: 30, Place: 1, Of: 3},
		"Cy":  {Class: "hosted", Score: 20, Place: 2, Of: 3},
		"Ana": {Class: "hosted", Score: 10, Place: 3, Of: 3},
		"Own": {Class: "own", Score: 99, Place: 1, Of: 1},
	}
	for name, w := range want {
		code, body := getCard(g, name)
		var c cardView
		if code != 200 || json.Unmarshal([]byte(body), &c) != nil || c != w {
			t.Errorf("%s: %d %s, want %+v", name, code, body, w)
		}
	}
	if code, _ := getCard(g, "Nobody"); code != 404 {
		t.Errorf("an unknown taxi: %d, want 404", code)
	}

	g.mu.Lock()
	for _, v := range g.order {
		if v.Name == "Bo" {
			v.Parked = true
		}
	}
	g.mu.Unlock()
	g.publish()
	for name, w := range map[string][2]int{"Bo": {1, 3}, "Cy": {1, 2}, "Ana": {2, 2}} {
		_, body := getCard(g, name)
		var c cardView
		json.Unmarshal([]byte(body), &c)
		if c.Place != w[0] || c.Of != w[1] {
			t.Errorf("with Bo parked, %s: %s, want place %d of %d", name, body, w[0], w[1])
		}
	}
}

// TestCardRanksByTheWindow: with the window on, the place is the window's and the card carries
// the window's points and minutes, as the phone's board shows them.
func TestCardRanksByTheWindow(t *testing.T) {
	s := &State{WindowMin: 30, Vehicles: []vehicleState{
		{Name: "Ana", Class: "hosted", Score: 50, Window: &windowView{Points: 5, Rank: 2}},
		{Name: "Bo", Class: "hosted", Score: 10, Window: &windowView{Points: 9, Rank: 1}},
	}}
	c, ok := cardOf(s, "Ana")
	if !ok || c.Place != 2 || c.Of != 2 || c.Points == nil || *c.Points != 5 || c.WindowMin != 30 || c.Score != 50 {
		t.Fatalf("Ana with the window on: %+v", c)
	}
}

// TestCardIsSmall: at 120 taxis a card read stays under 150 bytes while /state is tens of kB, so
// a phone on its card adds next to nothing to the room's network.
// The card is read from the tick's copy, so a read does not wait for the game lock.
func TestCardIsSmall(t *testing.T) {
	g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	g.window = 30
	for i := 0; i < 120; i++ {
		if _, err := g.Register(fmt.Sprintf("Taxi %03d", i), "", ""); err != nil {
			t.Fatal(err)
		}
	}
	g.publish()
	rec := httptest.NewRecorder()
	g.ServeState(rec, httptest.NewRequest("GET", "/state", nil))
	state := rec.Body.Len()

	g.mu.Lock() // a tick holds the lock
	done := make(chan [2]any, 1)
	go func() { code, body := getCard(g, "Taxi 060"); done <- [2]any{code, body} }()
	var got [2]any
	select {
	case got = <-done:
		g.mu.Unlock()
	case <-time.After(time.Second):
		g.mu.Unlock()
		t.Fatal("GET /card waited for the game lock")
	}
	body := got[1].(string)
	if got[0].(int) != 200 || !strings.Contains(body, `"of":120`) {
		t.Fatalf("card: %v %s", got[0], body)
	}
	if len(body) >= 150 {
		t.Errorf("a card read is %d B (%s), want under 150", len(body), strings.TrimSpace(body))
	}
	t.Logf("at 120 taxis: /state %d B, /card %d B", state, len(body))
}

// TestJoinPageShowsTheCard: the join page holds the card, hidden until the taxi is found, with
// the laptop's way in; join.js reads the card from /card, by name.
func TestJoinPageShowsTheCard(t *testing.T) {
	site := webText(t)
	page := site["web/join/index.html"]
	for _, want := range []string{
		`id="tally" aria-label="Your taxi now" hidden>`, `id="tally-place"`, `id="tally-score"`,
		`<a href="/workshop/" id="tally-laptop">Deploy on a laptop for the full dashboard</a>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("web/join/index.html lacks %s", want)
		}
	}
	js := site["web/join/join.js"]
	for _, want := range []string{"fetch(`/card?name=${encodeURIComponent(t.name)}`", "if (v.class === 'hosted') card(t);", "document.hidden"} {
		if !strings.Contains(js, want) {
			t.Errorf("web/join/join.js lacks %s", want)
		}
	}
}
