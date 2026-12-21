package main

// The Cloud Run regions and their price bands (pricing). A taxi's
// region comes from its deterministic URL (runServiceName) and is checked
// against the name its read returns; a region not in this table, or a read that
// names another region, is priced as if at the ceiling (pricing.go).
//
// The bands: near is
// europe-west4, where the referee runs; Europe is every other europe-* region;
// far is the rest, me-* included. Near is near the referee, not the room.
//
// The regions are https://docs.cloud.google.com/run/docs/locations, read raw
// 2026-12-01T13:57:53Z (HTTP 200, 136,080 bytes, "Last updated 2026-11-25 UTC"):
// 20 under "Subject to Tier 1 pricing" and 23 under "Tier 2 pricing", 43 in all,
// with the page's own location names. Cloud Run's real-money tiers are not the bands.
//
// The leaf is the carbon mark: a mark on the board, no points
// change. It is the "Low CO2" label of
// https://cloud.google.com/sustainability/region-carbon, read raw
// 2026-11-27T15:04:43Z ("Last updated 2026-11-10 UTC", 2025 data). The page's
// rule: "a Google CFE% of at least 75%, or, if CFE% information is not
// available, a grid carbon intensity of maximum 200 gCO2eq/kWh." The page has 19
// rows with the label; us-central2 is not a Cloud Run region, so 18 rows here
// carry it. asia-southeast3 has no row on that page, so no leaf.

type cloudRunRegion struct {
	Region, Location string
	Band             band
	Leaf             bool // Low CO2 on the region-carbon page
}

var cloudRunRegions = []cloudRunRegion{
	// Subject to Tier 1 pricing
	{"asia-east1", "Taiwan", bandFar, false},
	{"asia-northeast1", "Tokyo", bandFar, false},
	{"asia-northeast2", "Osaka", bandFar, false},
	{"asia-south1", "Mumbai, India", bandFar, false},
	{"asia-southeast3", "Bangkok", bandFar, false},
	{"europe-north1", "Finland", bandEurope, true},
	{"europe-north2", "Stockholm", bandEurope, true},
	{"europe-southwest1", "Madrid", bandEurope, true},
	{"europe-west1", "Belgium", bandEurope, true},
	{"europe-west4", "Netherlands", bandNear, true},
	{"europe-west8", "Milan", bandEurope, true},
	{"europe-west9", "Paris", bandEurope, true},
	{"me-west1", "Tel Aviv", bandFar, false},
	{"northamerica-south1", "Mexico", bandFar, false},
	{"us-central1", "Iowa", bandFar, true},
	{"us-east1", "South Carolina", bandFar, false},
	{"us-east4", "Northern Virginia", bandFar, false},
	{"us-east5", "Columbus", bandFar, false},
	{"us-south1", "Dallas", bandFar, true},
	{"us-west1", "Oregon", bandFar, true},
	// Tier 2 pricing
	{"africa-south1", "Johannesburg", bandFar, false},
	{"asia-east2", "Hong Kong", bandFar, false},
	{"asia-northeast3", "Seoul, South Korea", bandFar, false},
	{"asia-southeast1", "Singapore", bandFar, false},
	{"asia-southeast2", "Jakarta", bandFar, false},
	{"asia-south2", "Delhi, India", bandFar, false},
	{"australia-southeast1", "Sydney", bandFar, false},
	{"australia-southeast2", "Melbourne", bandFar, false},
	{"europe-central2", "Warsaw, Poland", bandEurope, true},
	{"europe-west10", "Berlin", bandEurope, false},
	{"europe-west12", "Turin", bandEurope, true},
	{"europe-west2", "London, UK", bandEurope, true},
	{"europe-west3", "Frankfurt, Germany", bandEurope, false},
	{"europe-west6", "Zurich, Switzerland", bandEurope, true},
	{"me-central1", "Doha", bandFar, false},
	{"me-central2", "Dammam", bandFar, false},
	{"northamerica-northeast1", "Montreal", bandFar, true},
	{"northamerica-northeast2", "Toronto", bandFar, true},
	{"southamerica-east1", "Sao Paulo, Brazil", bandFar, true},
	{"southamerica-west1", "Santiago, Chile", bandFar, true},
	{"us-west2", "Los Angeles", bandFar, false},
	{"us-west3", "Salt Lake City", bandFar, false},
	{"us-west4", "Las Vegas", bandFar, false},
}

var regionByName = func() map[string]cloudRunRegion {
	m := make(map[string]cloudRunRegion, len(cloudRunRegions))
	for _, r := range cloudRunRegions {
		m[r.Region] = r
	}
	return m
}()

// leafOf is the carbon mark for a taxi URL: true when the deterministic URL
// names a region whose row carries the leaf. A hosted taxi (no URL), a URL not
// in the deterministic form, or a region not in the table gets no leaf.
func leafOf(url string) bool {
	name, ok := runServiceName(url)
	if !ok {
		return false
	}
	r, ok := lookupRegion(regionOf(name))
	return ok && r.Leaf
}

// lookupRegion is a region's row, and whether the table has it.
func lookupRegion(region string) (cloudRunRegion, bool) {
	r, ok := regionByName[region]
	return r, ok
}
