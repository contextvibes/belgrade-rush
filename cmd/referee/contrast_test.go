package main

import (
	"fmt"
	"io/fs"
	"math"
	"regexp"
	"strconv"
	"testing"
)

// tokenColours reads tokens.css and returns each colour token's value by theme. A token
// written light-dark(a, b) has two values; a plain #rrggbb has the same in both.
func tokenColours(t *testing.T) map[string][2]string {
	t.Helper()
	b, err := fs.ReadFile(webFS, "web/tokens.css")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][2]string{}
	pair := regexp.MustCompile(`(--[a-z0-9-]+):\s*light-dark\((#[0-9a-fA-F]{6}),\s*(#[0-9a-fA-F]{6})\);`)
	one := regexp.MustCompile(`(--[a-z0-9-]+):\s*(#[0-9a-fA-F]{6});`)
	for _, m := range pair.FindAllStringSubmatch(string(b), -1) {
		out[m[1]] = [2]string{m[2], m[3]}
	}
	for _, m := range one.FindAllStringSubmatch(string(b), -1) {
		out[m[1]] = [2]string{m[2], m[2]}
	}
	return out
}

// luminance is WCAG 2's relative luminance of #rrggbb.
func luminance(hex string) float64 {
	ch := func(i int) float64 {
		n, _ := strconv.ParseUint(hex[i:i+2], 16, 8)
		c := float64(n) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(1) + 0.7152*ch(3) + 0.0722*ch(5)
}

// contrast is WCAG 2's contrast ratio of two colours, from 1 to 21.
func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// Every text and ground pair the site uses meets WCAG AA (4.5:1) in both themes, and every
// line that carries meaning without an edge meets 3:1. The pairs are the style guide's
// (docs/style-guide.md § Contrast); a new pair on a page goes in this table first.
// Run with -v to print each ratio.
func TestContrastIsAA(t *testing.T) {
	c := tokenColours(t)
	text := [][2]string{
		// the three inks on the three grounds
		{"--ink", "--bg"}, {"--ink", "--surface"}, {"--ink", "--surface-2"},
		{"--ink-2", "--bg"}, {"--ink-2", "--surface"}, {"--ink-2", "--surface-2"},
		{"--ink-3", "--bg"}, {"--ink-3", "--surface"}, {"--ink-3", "--surface-2"},
		// turned round: the stop you are on, a pressed button, the skip link
		{"--bg", "--ink"},
		// ink on each of the four accents as a fill
		{"--on-accent", "--blue"}, {"--on-accent", "--red"}, {"--on-accent", "--yellow"}, {"--on-accent", "--green"},
		// the action colour's text: the big screen's button
		{"--on-action", "--action"},
		// the dark readout and code blocks
		{"--panel-ink", "--panel"}, {"--panel-ink", "--panel-2"}, {"--panel-ink-2", "--panel"}, {"--panel-ink-2", "--panel-2"},
		{"--on-accent", "--paper"}, // the QR code's dark modules on its white ground
		// street names on the drawn and the real map
		{"--map-label", "--land"},
	}
	lines := [][2]string{
		// edges and rings that stand alone
		{"--ink", "--bg"}, {"--ink", "--surface"}, {"--ink-3", "--bg"}, {"--ink-3", "--surface"},
		{"--blue", "--bg"}, {"--blue", "--surface"}, // the focus ring
		{"--action", "--bg"}, {"--action", "--surface"}, // an on switch and the focus ring on the big screen
		// a state dot on the readout is read against its --case edge (the pairs below), not the
		// panel, which is light grey by day
		// a coloured leg is read against its --case edge, not against the ground
		{"--blue", "--case"}, {"--red", "--case"}, {"--yellow", "--case"}, {"--green", "--case"},
	}
	check := func(kind string, pairs [][2]string, min float64) {
		for _, p := range pairs {
			fg, okf := c[p[0]]
			bg, okb := c[p[1]]
			if !okf || !okb {
				t.Errorf("%s on %s: not a colour token in tokens.css", p[0], p[1])
				continue
			}
			for i, theme := range []string{"light", "night"} {
				r := contrast(fg[i], bg[i])
				line := fmt.Sprintf("%-5s %-5s %-13s on %-12s %s on %s  %5.2f", kind, theme, p[0], p[1], fg[i], bg[i], r)
				if r < min {
					t.Errorf("%s  under %.1f", line, min)
				} else {
					t.Log(line)
				}
			}
		}
	}
	check("text", text, 4.5)
	check("line", lines, 3)

	// The reason the four are never text: on the light ground none of them reaches 4.5.
	for _, a := range []string{"--blue", "--red", "--yellow", "--green"} {
		if r := contrast(c[a][0], c["--bg"][0]); r >= 4.5 {
			t.Errorf("%s on --bg reads %.2f in light: the rule that the four are never text needs another look", a, r)
		}
	}
}
