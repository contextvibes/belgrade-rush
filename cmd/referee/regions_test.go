package main

import (
	"sort"
	"strings"
	"testing"
)

// rulesBand is the band rule, written apart from the table so the test
// can hold each row to it: near is europe-west4; Europe every other europe-*;
// far the rest.
func rulesBand(region string) band {
	switch {
	case region == "europe-west4":
		return bandNear
	case strings.HasPrefix(region, "europe-"):
		return bandEurope
	default:
		return bandFar
	}
}

// pageRegions are the 43 Cloud Run regions of run/docs/locations as read raw
// 2026-12-01T13:57:53Z, Tier 1 then Tier 2, in the page's order.
var pageRegions = []string{
	"asia-east1", "asia-northeast1", "asia-northeast2", "asia-south1", "asia-southeast3",
	"europe-north1", "europe-north2", "europe-southwest1", "europe-west1", "europe-west4",
	"europe-west8", "europe-west9", "me-west1", "northamerica-south1", "us-central1",
	"us-east1", "us-east4", "us-east5", "us-south1", "us-west1",
	"africa-south1", "asia-east2", "asia-northeast3", "asia-southeast1", "asia-southeast2",
	"asia-south2", "australia-southeast1", "australia-southeast2", "europe-central2",
	"europe-west10", "europe-west12", "europe-west2", "europe-west3", "europe-west6",
	"me-central1", "me-central2", "northamerica-northeast1", "northamerica-northeast2",
	"southamerica-east1", "southamerica-west1", "us-west2", "us-west3", "us-west4",
}

// TestRegionsAllWithABand lists every region in the table with its band, holds
// each band to the rule, and the table to the page's 43.
func TestRegionsAllWithABand(t *testing.T) {
	if len(cloudRunRegions) != 43 || len(regionByName) != 43 {
		t.Fatalf("%d rows, %d distinct; want 43", len(cloudRunRegions), len(regionByName))
	}
	var got []string
	count := map[band]int{}
	for _, r := range cloudRunRegions {
		if r.Band != rulesBand(r.Region) {
			t.Errorf("%s (%s): %s; the rule says %s", r.Region, r.Location, r.Band, rulesBand(r.Region))
		}
		count[r.Band]++
		got = append(got, r.Region)
		t.Logf("%-24s %-20s %s", r.Region, r.Location, r.Band)
	}
	want := append([]string(nil), pageRegions...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("table %v\n page %v", got, want)
	}
	t.Logf("near %d, Europe %d, far %d", count[bandNear], count[bandEurope], count[bandFar])
	if count[bandNear] != 1 || count[bandEurope] != 12 || count[bandFar] != 30 {
		t.Errorf("near %d, Europe %d, far %d; want 1, 12, 30", count[bandNear], count[bandEurope], count[bandFar])
	}
}

// TestRegionsPriceEachBand: a taxi in each band is priced as the table says,
// and one in a region the table lacks, or whose read names another region, is
// priced as if at the ceiling.
func TestRegionsPriceEachBand(t *testing.T) {
	p := testPricing()
	base := (4*1 + 2*0.5) * 3.0 // the fixture: 1 vCPU, 512Mi, 3 instances
	for _, region := range []string{"europe-west4", "europe-west3", "europe-north2", "us-central1", "asia-southeast3", "me-central2"} {
		row, _ := lookupRegion(region)
		name := "projects/000000000000/locations/" + region + "/services/taxi"
		got := p.price(readOf(name, serviceWith(t, nil)))
		want := base * p.Bands[row.Band]
		if !got.Readable || got.Band != row.Band || !near(got.PerMin, want) {
			t.Errorf("%s: %s", region, got)
		} else {
			t.Logf("%-16s → %s", region, got)
		}
	}
	atCeiling := (4*2 + 2*2) * 3.0
	// us-central2 has a carbon row but is not a Cloud Run region.
	name := "projects/000000000000/locations/us-central2/services/taxi"
	got := p.price(readOf(name, serviceWith(t, nil)))
	if got.Readable || got.Band != bandNear || !near(got.PerMin, atCeiling) || !strings.Contains(got.Why, "not in the Cloud Run region table") {
		t.Errorf("us-central2: %s; want priced at the ceiling, near", got)
	} else {
		t.Logf("%-16s → %s", "us-central2", got)
	}
	// The read names europe-west3 while the URL says europe-west4.
	rr := readOf(taxiName, serviceWith(t, nil))
	rr.Service.Name = "projects/attendee-proj/locations/europe-west3/services/taxi"
	got = p.price(rr)
	if got.Readable || !near(got.PerMin, atCeiling) || !strings.Contains(got.Why, "the read names region europe-west3, the URL europe-west4") {
		t.Errorf("mismatch: %s; want priced at the ceiling", got)
	} else {
		t.Logf("%-16s → %s", "mismatch", got)
	}
}
