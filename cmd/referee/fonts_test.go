package main

import (
	"os"
	"strings"
	"testing"
)

// The site's Roboto covers Latin and ten Serbian Latin letters only (web/fonts/fonts.css): a stop,
// a taxi's name or a horn with any other letter past Latin would show in the system's font, or,
// served the whole Latin Extended file again, cost a phone 24 kB.
func TestGameTextFitsTheFonts(t *testing.T) {
	css, err := os.ReadFile("web/fonts/fonts.css")
	if err != nil {
		t.Fatal(err)
	}
	const serbian = "U+0106-0107, U+010C-010D, U+0110-0111, U+0160-0161, U+017D-017E"
	if !strings.Contains(string(css), "unicode-range: "+serbian+";") {
		t.Fatalf("fonts.css has no face with unicode-range %s", serbian)
	}
	if strings.Contains(string(css), "roboto-100-900-latin-ext.woff2") {
		t.Error("fonts.css still serves Roboto's whole latin-ext file")
	}
	if _, err := os.Stat("web/fonts/roboto-100-900-sr-latn.woff2"); err != nil {
		t.Error(err)
	}
	covered := func(r rune) bool {
		switch {
		case r <= 0xFF, r >= 0x2000 && r <= 0x206F: // the latin face: ASCII, Latin-1, punctuation
			return true
		}
		return strings.ContainsRune("ĆćČčŠšŽžĐđ", r)
	}
	check := func(what, s string) {
		for _, r := range s {
			if !covered(r) {
				t.Errorf("%s %q: %q (U+%04X) is in neither Roboto face", what, s, r, r)
			}
		}
	}
	for city, ls := range cities {
		for _, l := range ls {
			check("city "+city+": stop", l.Name)
		}
	}
	for _, w := range append(append([]string{}, nameAdjectives...), nameNouns...) {
		check("taxi name word", w)
	}
	for _, h := range horns {
		check("horn", h)
	}
}
