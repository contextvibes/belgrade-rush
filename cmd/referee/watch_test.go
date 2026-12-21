package main

import (
	"strings"
	"testing"
)

// The phone view is served at /watch itself, with its script and stylesheet beside it: a phone
// that follows a link should not take a redirect first.
func TestWatchIsServedInPlace(t *testing.T) {
	w := siteGet(t, siteConfig{Game: "X"}, "/watch")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `id="board"`) {
		t.Fatalf("GET /watch: status %d, Location %q; want 200 with the leaderboard", w.Code, w.Header().Get("Location"))
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("GET /watch: Content-Type %q, want text/html", ct)
	}
	for _, path := range []string{"/watch/", "/watch/watch.js", "/watch/watch.css"} {
		if w := siteGet(t, siteConfig{Game: "X"}, path); w.Code != 200 {
			t.Fatalf("GET %s: status %d, want 200", path, w.Code)
		}
	}
}

// The phone view leaves a place for what waits on it: the lock beside a name and a line for it
// , and the cost lines. A later Task adds to these places, so they stay.
func TestWatchKeepsRoomForTheLockAndTheCost(t *testing.T) {
	site := webText(t)
	page, js := site["web/watch/index.html"], site["web/watch/watch.js"]
	for _, id := range []string{`id="you-notes"`, `id="foot-notes"`} {
		if !strings.Contains(page, id) {
			t.Errorf("web/watch/index.html lacks %s", id)
		}
	}
	if !strings.Contains(js, "'badges'") {
		t.Errorf("web/watch/watch.js draws no .badges beside a name")
	}
}

// The strategy lab: /watch holds a place for it under the picker and
// loads its script before its own; the lab reads nothing of its own (it is built from the /state
// watch.js already reads, so it adds no byte to the poll), and it calls no strategy best.
func TestWatchHasTheStrategyLab(t *testing.T) {
	site := webText(t)
	page, lab, js := site["web/watch/index.html"], site["web/watch/lab.js"], site["web/watch/watch.js"]
	if lab == "" {
		t.Fatal("web/watch/lab.js is missing")
	}
	if !strings.Contains(page, `<div id="lab" class="lab" hidden></div>`) {
		t.Errorf("web/watch/index.html has no place for the lab")
	}
	// The card comes first on a slow network: watch.js fetches the lab
	// after the first read of /state, so the page must not load it up front.
	if strings.Contains(page, `/watch/lab.js`) || !strings.Contains(js, `lazy('/watch/lab.js')`) {
		t.Errorf("/watch/lab.js must be fetched by watch.js after the card, not by web/watch/index.html")
	}
	if !strings.Contains(js, "lab(s, v)") {
		t.Errorf("web/watch/watch.js does not feed the lab each read of /state")
	}
	for _, banned := range []string{"fetch(", "XMLHttpRequest", "sendBeacon", "WebSocket", "EventSource"} {
		if strings.Contains(lab, banned) {
			t.Errorf("web/watch/lab.js makes a request of its own (%s): the lab must add nothing to the network", banned)
		}
	}
	if strings.Contains(strings.ToLower(lab), "best") {
		t.Errorf("web/watch/lab.js says best: no strategy is labelled best")
	}
}
