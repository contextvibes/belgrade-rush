package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// encodePolyline is the encoded polyline format that decodePolyline reads, for the fake
// Routes API below: the test makes its own line, so no Google answer is kept here.
func encodePolyline(pts [][2]float64) string {
	var b strings.Builder
	var plat, plng int
	num := func(v int) {
		u := v << 1
		if v < 0 {
			u = ^u
		}
		for u >= 0x20 {
			b.WriteByte(byte((0x20 | (u & 0x1f)) + 63))
			u >>= 5
		}
		b.WriteByte(byte(u + 63))
	}
	for _, p := range pts {
		lat, lng := int(p[0]*1e5+0.5), int(p[1]*1e5+0.5)
		num(lat - plat)
		num(lng - plng)
		plat, plng = lat, lng
	}
	return b.String()
}

func TestPolylineRoundTrip(t *testing.T) {
	in := [][2]float64{{44.8, 20.46}, {44.81, 20.45}, {44.79, 20.47}}
	out := decodePolyline(encodePolyline(in))
	if len(out) != len(in) {
		t.Fatalf("%v, want %v", out, in)
	}
	for i := range in {
		if d := out[i][0] - in[i][0] + out[i][1] - in[i][1]; d > 1e-5 || d < -1e-5 {
			t.Errorf("point %d: %v, want %v", i, out[i], in[i])
		}
	}
}

// countingRoutes points fetchRoute at a server that counts its calls and answers each with
// a two-point route, and puts the endpoint back when the test ends.
func countingRoutes(t *testing.T) *int64 {
	t.Helper()
	var n int64
	line := encodePolyline([][2]float64{{44.8, 20.46}, {44.81, 20.45}})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&n, 1)
		json.NewEncoder(w).Encode(map[string]any{"routes": []any{map[string]any{
			"distanceMeters": 1000, "duration": "100s", "staticDuration": "90s",
			"polyline": map[string]string{"encodedPolyline": line}}}})
	}))
	old := routesURL
	routesURL = srv.URL
	t.Cleanup(func() { routesURL = old; srv.Close() })
	return &n
}

func withCity(t *testing.T, name string) {
	t.Helper()
	old := landmarks
	if err := useCity(name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { landmarks = old })
}

// Without a key: straight lines and no call. With one: one call per directed pair, then the
// cache file answers until the TTL runs out.
func TestRoutesFromTheKeyAndTheCache(t *testing.T) {
	withCity(t, "belgrade")
	n := countingRoutes(t)
	cache := t.TempDir() + "/routes.json"
	if _, source := loadRoutes("", cache, time.Hour); source != "straight" || *n != 0 {
		t.Fatalf("no key: source %s, %d calls; want straight, 0", source, *n)
	}
	routes, source := loadRoutes("a-key", cache, time.Hour)
	if source != "google" || len(routes) != 210 || *n != 210 {
		t.Fatalf("a key: source %s, %d routes, %d calls; want google, 210, 210 (15 landmarks)", source, len(routes), *n)
	}
	if _, source := loadRoutes("a-key", cache, time.Hour); source != "google" || *n != 210 {
		t.Errorf("within the TTL: source %s, %d calls; want google and no new call", source, *n)
	}
	if _, source := loadRoutes("", cache, time.Hour); source != "google" {
		t.Errorf("the cache without a key: source %s, want google", source)
	}
	if _, source := loadRoutes("a-key", cache, time.Nanosecond); source != "google" || *n != 420 {
		t.Errorf("after the TTL: source %s, %d calls; want google, 420", source, *n)
	}
}

// A cache file that lacks one pair costs one call for that pair only.
func TestRoutesAskOnlyForWhatTheCacheLacks(t *testing.T) {
	withCity(t, "belgrade")
	n := countingRoutes(t)
	cache := t.TempDir() + "/routes.json"
	loadRoutes("a-key", cache, time.Hour)
	b, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	var c routeCache
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	for k := range c.Routes {
		delete(c.Routes, k)
		break
	}
	b, _ = json.Marshal(c)
	os.WriteFile(cache, b, 0o644)
	*n = 0
	if _, source := loadRoutes("a-key", cache, time.Hour); *n != 1 || source != "google" {
		t.Errorf("%d calls for one missing pair, source %s; want 1, google", *n, source)
	}
}

// Nothing from the Routes API is built in, so the deployed referee gets the server key from
// Secret Manager beside the browser key, and the key is never on the command line.
func TestDeployGivesTheRoutesKey(t *testing.T) {
	out, err, _ := runScript(t, "deploy-referee.sh", projectEnv, "--dry-run")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "--set-secrets=GOOGLE_MAPS_BROWSER_KEY=belgrade-rush-browser:latest,GOOGLE_ROUTES_API_KEY=belgrade-rush-server:latest ") {
		t.Errorf("the deploy must pass both keys from Secret Manager:\n%s", out)
	}
}
