package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type cachedRoute struct {
	Dur      float64 `json:"dur"`
	Static   float64 `json:"static"`
	Meters   float64 `json:"meters"`
	Polyline string  `json:"polyline"`
}

type routeCache struct {
	Fetched time.Time              `json:"fetched"`
	Routes  map[string]cachedRoute `json:"routes"`
}

// routesURL and routesClient are what fetchRoute calls; tests point them at a counting server.
var (
	routesURL    = "https://routes.googleapis.com/directions/v2:computeRoutes"
	routesClient = &http.Client{Timeout: 15 * time.Second}
)

func landmarkPairs() [][2]Landmark {
	var pairs [][2]Landmark
	for _, a := range landmarks {
		for _, b := range landmarks {
			if a.ID != b.ID {
				pairs = append(pairs, [2]Landmark{a, b})
			}
		}
	}
	return pairs
}

// fetchPairs asks the Routes API once for each pair given and returns the answers; it is
// the only place that calls Google. failed counts the pairs with no answer.
func fetchPairs(key string, pairs [][2]Landmark) (got map[string]cachedRoute, failed int) {
	got = map[string]cachedRoute{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, p := range pairs {
		wg.Add(1)
		sem <- struct{}{}
		go func(a, b Landmark) {
			defer wg.Done()
			defer func() { <-sem }()
			cr, err := fetchRoute(key, a, b)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if failed == 0 {
					log.Printf("routes: %s>%s: %v", a.ID, b.ID, err)
				}
				failed++
				return
			}
			got[a.ID+">"+b.ID] = cr
		}(p[0], p[1])
	}
	wg.Wait()
	return got, failed
}

// loadRoutes returns one route per directed landmark pair. With a key it asks the Routes API
// (traffic-aware) for the pairs the local cache file does not hold, and keeps the answers in
// that file for ttl. Without a key, or for any pair Google does not answer, it draws a
// straight line. Nothing from the Routes API is kept in the repository or the image.
func loadRoutes(key, cachePath string, ttl time.Duration) (map[string]*Route, string) {
	pairs := landmarkPairs()
	cache := routeCache{Routes: map[string]cachedRoute{}}
	if b, err := os.ReadFile(cachePath); err == nil {
		var c routeCache
		if json.Unmarshal(b, &c) == nil && time.Since(c.Fetched) < ttl && c.Routes != nil {
			cache = c
		}
	}
	if key != "" {
		var missing [][2]Landmark
		for _, p := range pairs {
			if _, ok := cache.Routes[p[0].ID+">"+p[1].ID]; !ok {
				missing = append(missing, p)
			}
		}
		if len(missing) > 0 {
			log.Printf("routes: asking Google for %d of %d", len(missing), len(pairs))
			got, failed := fetchPairs(key, missing)
			for k, cr := range got {
				cache.Routes[k] = cr
			}
			if failed > 0 {
				log.Printf("routes: %d pairs failed, drawn as straight lines", failed)
			}
			if len(got) > 0 {
				if cache.Fetched.IsZero() {
					cache.Fetched = time.Now()
				}
				os.MkdirAll(filepath.Dir(cachePath), 0o755)
				b, _ := json.Marshal(cache)
				os.WriteFile(cachePath, b, 0o644)
			}
		}
	}

	out := map[string]*Route{}
	google := 0
	for _, p := range pairs {
		k := p[0].ID + ">" + p[1].ID
		var r *Route
		if cr, ok := cache.Routes[k]; ok {
			if pts := decodePolyline(cr.Polyline); len(pts) >= 2 && cr.Dur > 0 {
				r = &Route{Dur: cr.Dur, Static: cr.Static, Meters: cr.Meters, Pts: pts}
				google++
			}
		}
		if r == nil {
			m := haversine(p[0].Lat, p[0].Lng, p[1].Lat, p[1].Lng)
			d := m / (25.0 / 3.6) // 25 km/h as the crow flies
			r = &Route{Dur: d, Static: d, Meters: m,
				Pts: [][2]float64{{p[0].Lat, p[0].Lng}, {p[1].Lat, p[1].Lng}}}
		}
		r.prepare()
		out[k] = r
	}
	source := "straight"
	if google == len(pairs) {
		source = "google"
	} else if google > 0 {
		source = fmt.Sprintf("google %d/%d", google, len(pairs))
	}
	return out, source
}

func fetchRoute(key string, a, b Landmark) (cachedRoute, error) {
	wp := func(l Landmark) map[string]any {
		return map[string]any{"location": map[string]any{"latLng": map[string]any{"latitude": l.Lat, "longitude": l.Lng}}}
	}
	body, _ := json.Marshal(map[string]any{
		"origin": wp(a), "destination": wp(b),
		"travelMode": "DRIVE", "routingPreference": "TRAFFIC_AWARE",
	})
	req, _ := http.NewRequest("POST", routesURL, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", key)
	req.Header.Set("X-Goog-FieldMask", "routes.duration,routes.staticDuration,routes.distanceMeters,routes.polyline.encodedPolyline")
	resp, err := routesClient.Do(req)
	if err != nil {
		return cachedRoute{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return cachedRoute{}, fmt.Errorf("HTTP %d: %.300s", resp.StatusCode, raw)
	}
	var out struct {
		Routes []struct {
			DistanceMeters float64 `json:"distanceMeters"`
			Duration       string  `json:"duration"`
			StaticDuration string  `json:"staticDuration"`
			Polyline       struct {
				EncodedPolyline string `json:"encodedPolyline"`
			} `json:"polyline"`
		} `json:"routes"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Routes) == 0 {
		return cachedRoute{}, fmt.Errorf("no route in answer: %.200s", raw)
	}
	r := out.Routes[0]
	secs := func(s string) float64 { f, _ := strconv.ParseFloat(strings.TrimSuffix(s, "s"), 64); return f }
	cr := cachedRoute{Dur: secs(r.Duration), Static: secs(r.StaticDuration), Meters: r.DistanceMeters, Polyline: r.Polyline.EncodedPolyline}
	if cr.Static == 0 {
		cr.Static = cr.Dur
	}
	return cr, nil
}

func decodePolyline(s string) [][2]float64 {
	var pts [][2]float64
	var lat, lng int
	for i := 0; i < len(s); {
		for k := 0; k < 2; k++ {
			var res, shift int
			for {
				if i >= len(s) {
					return pts
				}
				b := int(s[i]) - 63
				i++
				res |= (b & 0x1f) << shift
				shift += 5
				if b < 0x20 {
					break
				}
			}
			d := res >> 1
			if res&1 != 0 {
				d = ^d
			}
			if k == 0 {
				lat += d
			} else {
				lng += d
			}
		}
		pts = append(pts, [2]float64{float64(lat) / 1e5, float64(lng) / 1e5})
	}
	return pts
}
