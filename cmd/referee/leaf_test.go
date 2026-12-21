package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// The leaf regions are the "Low CO2" rows of the region-carbon page that are Cloud Run
// regions (regions.go): 18, each in the region table.
func TestLeafRegions(t *testing.T) {
	var got []string
	for _, r := range cloudRunRegions {
		if r.Leaf {
			got = append(got, r.Region)
			if _, ok := lookupRegion(r.Region); !ok {
				t.Errorf("%s: a leaf region not found by lookupRegion", r.Region)
			}
		}
	}
	slices.Sort(got)
	if len(got) != 18 {
		t.Errorf("%d leaf regions; want 18", len(got))
	}
	t.Logf("%d leaf regions: %s", len(got), strings.Join(got, " "))
}

func TestLeafOnTheBoard(t *testing.T) {
	routes, _ := loadRoutes("", t.TempDir()+"/routes.json", time.Hour)
	g := NewGame(routes, "straight", 20, 2*time.Second)
	for _, c := range []struct{ name, url string }{
		{"West4", "https://cab-000000000000.europe-west4.run.app"},
		{"West3", "https://cab-000000000000.europe-west3.run.app"},
		{"Tagged", "https://blue---cab-000000000000.europe-north2.run.app"},
		{"NoRow", "https://cab-000000000000.asia-southeast3.run.app"},
		{"Central2", "https://cab-000000000000.us-central2.run.app"},
		{"Hashed", "https://cab-abc123xyz-ez.a.run.app"},
		{"Hosted", ""},
	} {
		if _, err := g.Register(c.name, c.url, ""); err != nil {
			t.Fatalf("register %s: %v", c.name, err)
		}
	}
	want := map[string]bool{"West4": true, "Tagged": true}
	for _, v := range g.State().Vehicles {
		if v.Leaf != want[v.Name] {
			t.Errorf("%s: leaf %v; want %v", v.Name, v.Leaf, want[v.Name])
		}
		t.Logf("%s: leaf %v", v.Name, v.Leaf)
	}
}
