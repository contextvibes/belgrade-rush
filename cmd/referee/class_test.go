package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

// stateClasses reads /state as a page does and gives each taxi's class by name.
func stateClasses(t *testing.T, g *Game) map[string]string {
	t.Helper()
	g.publish()
	rec := httptest.NewRecorder()
	g.ServeState(rec, httptest.NewRequest("GET", "/state", nil))
	var s struct {
		Vehicles []map[string]any `json:"vehicles"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, v := range s.Vehicles {
		c, _ := v["class"].(string)
		out[v["name"].(string)] = c
	}
	return out
}

// /state says which class a taxi is in: a taxi with no URL is
// hosted, one with its own URL is own, and a restart keeps both.
func TestStateSaysTheClass(t *testing.T) {
	g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	if _, err := g.Register("Phone", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Register("Car", "https://car-abc-ew.a.run.app", ""); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"Phone": classHosted, "Car": classOwn}
	for name, c := range stateClasses(t, g) {
		if c != want[name] {
			t.Errorf("%s: class %q on /state; want %q", name, c, want[name])
		}
	}
	g2 := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	g2.Restore(g.Snapshot())
	got := stateClasses(t, g2)
	if len(got) != 2 {
		t.Fatalf("after a restart /state lists %d taxis; want 2", len(got))
	}
	for name, c := range got {
		if c != want[name] {
			t.Errorf("after a restart %s: class %q; want %q", name, c, want[name])
		}
	}
}
