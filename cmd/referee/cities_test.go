package main

import (
	"encoding/json"
	"math"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// keepLandmarks puts the play area back after a test that changed it.
func keepLandmarks(t *testing.T) {
	t.Helper()
	was := landmarks
	t.Cleanup(func() { landmarks = was })
}

// A set a game can be played on: enough landmarks to travel between, each its own place and
// id, all in one city (a mistyped coordinate would put one on another continent).
func TestEveryCityIsAPlayableSet(t *testing.T) {
	id := regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	for name, set := range cities {
		if len(set) < 8 {
			t.Errorf("%s has %d landmarks, want 8 or more", name, len(set))
		}
		var lat, lng float64
		for _, l := range set {
			lat, lng = lat+l.Lat/float64(len(set)), lng+l.Lng/float64(len(set))
		}
		ids, names, spots := map[string]bool{}, map[string]bool{}, map[[2]float64]bool{}
		for _, l := range set {
			if !id.MatchString(l.ID) || strings.TrimSpace(l.Name) == "" {
				t.Errorf("%s: landmark %+v needs a slug id and a name", name, l)
			}
			if ids[l.ID] || names[l.Name] || spots[[2]float64{l.Lat, l.Lng}] {
				t.Errorf("%s: %+v repeats an id, a name or a place", name, l)
			}
			ids[l.ID], names[l.Name], spots[[2]float64{l.Lat, l.Lng}] = true, true, true
			if math.Abs(l.Lat-lat) > 0.15 || math.Abs(l.Lng-lng) > 0.15 {
				t.Errorf("%s: %s at %.4f,%.4f is more than 0.15 degrees from the set's centre %.4f,%.4f", name, l.Name, l.Lat, l.Lng, lat, lng)
			}
		}
	}
}

// The setting decides which landmarks /state serves: the big screen opens its map on them.
func TestTheCitySettingPicksTheLandmarks(t *testing.T) {
	keepLandmarks(t)
	if _, ok := cities[defaultCity]; !ok {
		t.Fatalf("the default city %q has no set", defaultCity)
	}
	for _, name := range cityNames() {
		if err := useCity(name); err != nil {
			t.Fatalf("useCity(%q): %v", name, err)
		}
		g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
		g.publish()
		rec := httptest.NewRecorder()
		g.ServeState(rec, httptest.NewRequest("GET", "/state", nil))
		var st struct{ Landmarks []Landmark }
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatalf("/state for %s: %v", name, err)
		}
		if !reflect.DeepEqual(st.Landmarks, cities[name]) {
			t.Errorf("/state for %s serves %v, want its own set %v", name, st.Landmarks, cities[name])
		}
	}
}

// A misspelt setting stops the referee with the known names; it never plays on another map.
func TestAnUnknownCityIsRefused(t *testing.T) {
	keepLandmarks(t)
	before := landmarks
	err := useCity("atlantis")
	if err == nil || !strings.Contains(err.Error(), "atlantis") || !strings.Contains(err.Error(), defaultCity) {
		t.Fatalf("useCity(atlantis) = %v, want an error naming it and the known cities", err)
	}
	if !reflect.DeepEqual(landmarks, before) {
		t.Fatal("a refused city changed the landmarks")
	}
}

// The deploy script validates CITY against its own list and passes it as RUSH_CITY; the list
// and the referee's sets stay level, and the script's default is the referee's.
func TestDeployScriptKnowsEveryCity(t *testing.T) {
	b, err := os.ReadFile("../../infra/deploy-referee.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := string(b)
	m := regexp.MustCompile(`(?m)^CITIES="([^"]*)"`).FindStringSubmatch(script)
	if m == nil {
		t.Fatal("deploy-referee.sh has no CITIES list")
	}
	if got := strings.Fields(m[1]); !reflect.DeepEqual(got, cityNames()) {
		t.Errorf("deploy-referee.sh CITIES = %v, the referee knows %v", got, cityNames())
	}
	if !strings.Contains(script, `CITY="${CITY:-`+defaultCity+`}"`) {
		t.Errorf("deploy-referee.sh does not default CITY to %s", defaultCity)
	}
	if !strings.Contains(script, "RUSH_CITY=$CITY") {
		t.Error("deploy-referee.sh does not pass CITY as RUSH_CITY")
	}
}
