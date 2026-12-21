package main

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Classes workshop.css styles and the style page does not draw, each with its reason. An entry
// that the style page starts to draw, or that workshop.css drops, fails the test, so the list
// cannot go stale.
var stylePageLeavesOut = map[string]string{
	"skip": "the skip link: off the page until it has the keyboard's focus",
	"hero": "the home page's own layout of headline and street grid; the grid itself is drawn",
	"wide": "the home page's full-width sections; the style page is one column, like a step's page",
	"open": "the top bar while its More list is open",
	"key":  "a callout variant no page uses",
}

var (
	cssBlock  = regexp.MustCompile(`\{[^{}]*\}`)
	cssClass  = regexp.MustCompile(`\.([a-z][a-z0-9-]*)`)
	classAttr = regexp.MustCompile(`class="([^"]*)"`)
	tokenName = regexp.MustCompile(`(?m)^\s*(--[a-z0-9-]+):`)
)

// The style page draws every part workshop.css styles, and names every colour, type size, space,
// corner and stroke in tokens.css (docs/style-guide.md § Parts). A part added to the guide is
// added to the style page in the same change.
func TestStylePageShowsEveryPart(t *testing.T) {
	site := webText(t)
	page := site["web/style/index.html"]

	// Selectors only: comments and declarations hold dots of their own (0.08em, tokens.css).
	selectors := cssBlock.ReplaceAllString(comment.ReplaceAllString(site["web/workshop/workshop.css"], ""), "")
	styled := map[string]bool{}
	for _, m := range cssClass.FindAllStringSubmatch(selectors, -1) {
		styled[m[1]] = true
	}
	if len(styled) < 60 {
		t.Fatalf("read %d classes from workshop.css; the reader missed the stylesheet", len(styled))
	}
	drawn := map[string]bool{}
	for _, m := range classAttr.FindAllStringSubmatch(page, -1) {
		for _, c := range strings.Fields(m[1]) {
			drawn[c] = true
		}
	}
	var missing []string
	for c := range styled {
		if _, out := stylePageLeavesOut[c]; !drawn[c] && !out {
			missing = append(missing, c)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("the style page does not draw these parts of workshop.css: .%s", strings.Join(missing, ", ."))
	}
	for c, why := range stylePageLeavesOut {
		if !styled[c] {
			t.Errorf("stylePageLeavesOut names .%s (%s), which workshop.css no longer styles", c, why)
		}
		if drawn[c] {
			t.Errorf("stylePageLeavesOut names .%s (%s), which the style page now draws", c, why)
		}
	}

	// Every value a page may use is named on the style page.
	shown := regexp.MustCompile(`^--(?:t|s|b)-[0-9]$|^--r-`)
	colours := tokenColours(t)
	named := 0
	for _, m := range tokenName.FindAllStringSubmatch(site["web/tokens.css"], -1) {
		name := m[1]
		if _, colour := colours[name]; !colour && !shown.MatchString(name) {
			continue
		}
		named++
		if !regexp.MustCompile(regexp.QuoteMeta(name) + `[^a-z0-9-]`).MatchString(page) {
			t.Errorf("the style page does not show %s", name)
		}
	}
	if named < 40 {
		t.Fatalf("checked %d tokens; the reader missed tokens.css", named)
	}
	// The four are printed with their values; the print is the token's.
	for _, a := range []string{"--blue", "--red", "--yellow", "--green"} {
		if want := a + "<br>" + colours[a][0]; !strings.Contains(page, want) {
			t.Errorf("the style page does not print %q", want)
		}
	}
}

// docs/style-guide.md gives every colour in tokens.css with the value it has there.
func TestStyleGuideGivesEveryColour(t *testing.T) {
	b, err := os.ReadFile("../../docs/style-guide.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	colours := tokenColours(t)
	if len(colours) < 20 {
		t.Fatalf("read %d colours from tokens.css", len(colours))
	}
	for name, v := range colours {
		row := "| `" + name + "` | `" + v[0] + "` | `" + v[1] + "` |"
		if v[0] == v[1] {
			row = "| `" + name + "` | `" + v[0] + "` |"
		}
		if !strings.Contains(doc, row) {
			t.Errorf("docs/style-guide.md has no row %q", row)
		}
	}
}
