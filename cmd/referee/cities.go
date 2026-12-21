package main

import (
	"fmt"
	"sort"
	"strings"
)

// The city is one deploy-time setting, like the game's name: -city, or RUSH_CITY, which
// infra/deploy-referee.sh passes from CITY. It picks the landmark set the game is played on,
// and so the map the big screen opens on. No page names a city (TestNoCityInTheSite).
const defaultCity = "belgrade"

// cities maps a city's setting to its landmarks. An id is a slug of the name and is what a
// brain answers with, so it never changes once a set is in use. Add a city here and to the
// CITIES list in infra/deploy-referee.sh (TestDeployScriptKnowsEveryCity holds the two level).
var cities = map[string][]Landmark{
	// The original set; points rounded to four places.
	"belgrade": {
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
		// Fakultet organizacionih nauka (FON), Jove Ilića 154, a faculty building in the south of
		// the set. The point is OpenStreetMap's way 810514511, read from the public Nominatim search
		// (https://nominatim.openstreetmap.org/) on 2026-12-08 and rounded to four places. Map
		// data © OpenStreetMap contributors, ODbL (https://www.openstreetmap.org/copyright).
		{"fon", "FON", 44.7725, 20.4751},
	},
}

// cityNames lists the settings the referee knows, in order.
func cityNames() []string {
	names := make([]string, 0, len(cities))
	for n := range cities {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// useCity makes the named city's landmarks the game's play area. It runs once, at start,
// before the game, the routes or the site are built; an unknown city is an error, so a
// misspelt setting stops the referee instead of playing on another city's map.
func useCity(name string) error {
	set, ok := cities[name]
	if !ok {
		return fmt.Errorf("unknown city %q; the known cities are %s", name, strings.Join(cityNames(), ", "))
	}
	landmarks = set
	return nil
}
