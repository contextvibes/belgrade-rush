package main

import (
	"math"
	"testing"
	"time"
)

// FON is a stop of the belgrade set, at
// OpenStreetMap's point for Fakultet organizacionih nauka, Jove Ilića 154, and the landmarks the
// set had before keep their ids and places: a brain answers with an id, so none may move.
func TestFONIsABelgradeStop(t *testing.T) {
	before := []Landmark{
		{"kalemegdan", "Kalemegdan", 44.8231, 20.4503},
		{"trg-republike", "Trg republike", 44.8163, 20.4603},
		{"skadarlija", "Skadarlija", 44.8178, 20.4645},
		{"dorcol", "Dorćol", 44.8270, 20.4610},
		{"slavija", "Slavija", 44.8025, 20.4665},
		{"hram", "Hram Svetog Save", 44.7981, 20.4690},
		{"vuk", "Vukov spomenik", 44.8055, 20.4785},
		{"autokomanda", "Autokomanda", 44.7880, 20.4720},
		{"marakana", "Marakana", 44.7832, 20.4648},
		{"waterfront", "Beograd na vodi", 44.8040, 20.4480},
		{"ada", "Ada Ciganlija", 44.7890, 20.4130},
		{"usce", "Ušće", 44.8155, 20.4365},
		{"arena", "Arena", 44.8142, 20.4213},
		{"zemun", "Zemun", 44.8480, 20.4110},
	}
	set := cities["belgrade"]
	if len(set) < len(before) {
		t.Fatalf("belgrade has %d landmarks, fewer than the %d it had", len(set), len(before))
	}
	for i, l := range before {
		if set[i] != l {
			t.Errorf("belgrade landmark %d is %+v; it was %+v, and an id never changes", i, set[i], l)
		}
	}
	var fon *Landmark
	for i := range set {
		if set[i].ID == "fon" {
			fon = &set[i]
		}
	}
	if fon == nil {
		t.Fatal("belgrade has no landmark fon")
	}
	if fon.Name != "FON" {
		t.Errorf("fon is named %q, want %q, as it is known", fon.Name, "FON")
	}
	// OpenStreetMap way 810514511 is at 44.7725326, 20.4751335: within 20 m of it.
	if d := haversine(fon.Lat, fon.Lng, 44.7725326, 20.4751335); d > 20 {
		t.Errorf("fon is %.0f m from OpenStreetMap's point for it, want 20 m or less", d)
	}
}

// A taxi carrying a passenger to FON drops them there and is paid, as at any stop.
func TestATaxiDeliversToFON(t *testing.T) {
	keepLandmarks(t)
	if err := useCity("belgrade"); err != nil {
		t.Fatal(err)
	}
	routes, _ := loadRoutes("", t.TempDir()+"/routes.json", time.Hour) // straight lines: no key
	g := NewGame(routes, "straight", 20, time.Second)
	v, err := g.Register("Fon Taxi", "", "token-fon")
	if err != nil {
		t.Fatal(err)
	}
	g.mu.Lock()
	fare := 12
	v.At, v.Carrying = "slavija", &Passenger{ID: "p", From: "slavija", To: "fon", Fare: fare}
	v.To, v.Arrive, v.lastAsk, v.pending = "fon", time.Now().Add(-time.Second), time.Now(), true
	g.mu.Unlock()
	g.step()
	g.mu.Lock()
	defer g.mu.Unlock()
	if v.At != "fon" || v.Carrying != nil || v.Deliveries != 1 || v.Score < fare {
		t.Fatalf("after the drive to fon: at %q, carrying %v, %d deliveries, score %d; want at fon, empty, 1, %d or more",
			v.At, v.Carrying, v.Deliveries, v.Score, fare)
	}
	if l := landmark("fon"); l == nil || math.Abs(l.Lat-44.7725) > 1e-9 {
		t.Fatalf("landmark(fon) = %v, want FON", l)
	}
}
