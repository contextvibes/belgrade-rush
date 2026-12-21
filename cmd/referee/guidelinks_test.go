package main

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// A link on a guide page that leaves the guide opens a new tab, so the attendee keeps the
// guide. The claim link has no address in the file: workshop.js
// fills its href and text from data-fill="creditUrl", and leaves its other attributes alone.
func TestGuideLinksOutOpenANewTab(t *testing.T) {
	pages, err := fs.Glob(webFS, "web/workshop/*.html")
	if err != nil {
		t.Fatal(err)
	}
	attr := func(tag, name string) string {
		if m := regexp.MustCompile(`\s` + name + `="([^"]*)"`).FindStringSubmatch(tag); m != nil {
			return m[1]
		}
		return ""
	}
	claims, out := []string{}, 0
	for _, page := range pages {
		b, err := webFS.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, tag := range regexp.MustCompile(`<a\s[^>]*>`).FindAllString(string(b), -1) {
			if attr(tag, "data-fill") == "creditUrl" {
				claims = append(claims, page)
			} else if !regexp.MustCompile(`^(https?:)?//`).MatchString(attr(tag, "href")) {
				continue
			}
			out++
			if attr(tag, "target") != "_blank" || !strings.Contains(" "+attr(tag, "rel")+" ", " noopener ") {
				t.Errorf(`%s: %s leaves the guide without target="_blank" and rel="noopener"`, page, tag)
			}
		}
	}
	if len(claims) != 1 || claims[0] != "web/workshop/01-credit.html" || out < 2 { // the claim link and the CLI install page
		t.Errorf("claim links on %v and %d links out; want one, on 01-credit.html, and at least 2", claims, out)
	}
}
