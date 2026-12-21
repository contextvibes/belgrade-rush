package main

import (
	"io/fs"
	"os"
	"strings"
	"testing"
)

// The big screen behind the join code in its address. The page
// shows the room's code and its QR code, so with a join code set it is served only to an
// address that holds the code; everything else lands on the guide.

const screenMark = `id="board"` // only the big screen has the board

// With a join code set, / and /index.html answer a 302 to the guide without the code or with a
// wrong one, and nothing may keep that answer: a visitor given the code later must get the page.
func TestBigScreenNeedsTheJoinCode(t *testing.T) {
	c := siteConfig{Game: "X", JoinCode: "tram-42"}
	for _, path := range []string{"/", "/?code=", "/?code=wrong", "/?code=tram-4", "/?code=tram-421", "/?code=TRAM-42",
		"/?other=tram-42", "/index.html", "/index.html?code=wrong"} {
		w := siteGet(t, c, path)
		if w.Code != 302 || w.Header().Get("Location") != "/workshop/" {
			t.Errorf("GET %s: status %d, Location %q; want 302 to /workshop/", path, w.Code, w.Header().Get("Location"))
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("GET %s: Cache-Control %q, want no-store", path, cc)
		}
		if strings.Contains(w.Body.String(), screenMark) {
			t.Errorf("GET %s: the answer holds the big screen", path)
		}
	}
	for _, path := range []string{"/?code=tram-42", "/index.html?code=tram-42", "/?x=1&code=tram-42"} {
		w := siteGet(t, c, path)
		if w.Code != 200 || !strings.Contains(w.Body.String(), screenMark) {
			t.Fatalf("GET %s: status %d, Location %q; want 200 with the big screen", path, w.Code, w.Header().Get("Location"))
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("GET %s: Cache-Control %q, want no-store", path, cc)
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
			t.Errorf("GET %s: Content-Type %q, want text/html", path, ct)
		}
		// The address holds the code: another host is sent the origin, never the query.
		if rp := w.Header().Get("Referrer-Policy"); rp != "strict-origin-when-cross-origin" {
			t.Errorf("GET %s: Referrer-Policy %q, want strict-origin-when-cross-origin", path, rp)
		}
	}
}

// Without a join code the big screen is open, as it was: a local run needs no code.
func TestBigScreenIsOpenWithoutAJoinCode(t *testing.T) {
	for _, path := range []string{"/", "/?code=anything"} {
		w := siteGet(t, siteConfig{Game: "X"}, path)
		if w.Code != 200 || !strings.Contains(w.Body.String(), screenMark) {
			t.Fatalf("GET %s with no join code: status %d, want 200 with the big screen", path, w.Code)
		}
	}
}

// The gate is on the big screen only: the guide, the join page, the phone view and what the
// pages load stay open with a join code set.
func TestTheRestOfTheSiteStaysOpenWithAJoinCode(t *testing.T) {
	c := siteConfig{Game: "X", JoinCode: "tram-42"}
	for _, path := range []string{"/workshop/", "/workshop/04-join.html", "/workshop/config.js", "/join", "/watch", "/style/",
		"/tokens.css", "/qr.js", "/fonts/fonts.css"} {
		if w := siteGet(t, c, path); w.Code != 200 {
			t.Errorf("GET %s with a join code set: status %d, want 200", path, w.Code)
		}
	}
}

// The referee compares the code and writes it nowhere: not into config.js, not into the big
// screen it serves, not into any other page. The page reads the code from its own address.
func TestTheJoinCodeIsWrittenIntoNoPage(t *testing.T) {
	const code = "tram-42-nowhere"
	c := siteConfig{Game: "X", JoinCode: code}
	for _, path := range []string{"/?code=" + code, "/", "/workshop/config.js", "/workshop/", "/workshop/04-join.html", "/join", "/join?code=" + code, "/watch"} {
		w := siteGet(t, c, path)
		if strings.Contains(w.Body.String(), code) {
			t.Errorf("GET %s: the answer holds the join code", path)
		}
		if loc := w.Header().Get("Location"); strings.Contains(loc, code) {
			t.Errorf("GET %s: Location %q holds the join code", path, loc)
		}
	}
}

// The compare takes the same time whatever the guess, as the one at /register does.
func TestBigScreenComparesTheCodeInConstantTime(t *testing.T) {
	src, err := os.ReadFile("site.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("code")), []byte(c.JoinCode))`) {
		t.Fatal("site.go no longer compares the big screen's code with subtle.ConstantTimeCompare")
	}
}

// The page puts what it read from its address on the page as text and into the QR code as
// numbers, and loads its QR encoder from this referee: no other host, no markup from the address.
func TestBigScreenShowsTheCodeAsText(t *testing.T) {
	web, _ := fs.Sub(webFS, "web")
	page, err := fs.ReadFile(web, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(page)
	for _, want := range []string{
		`<svg id="room-qr" role="img" aria-label="QR code of the join page">`,
		`document.getElementById('room-code').textContent = code;`,
		"qrMatrix(`${location.origin}/join${code ? `?code=${encodeURIComponent(code)}` : ''}`)",
		`const QUIET = 4, MODULE = 6;`,
		`<script src="qr.js"></script>`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the big screen no longer has %q", want)
		}
	}
	qr, err := fs.ReadFile(web, "qr.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"innerHTML", "http://", "https://", "import ", "require("} {
		if strings.Contains(string(qr), bad) {
			t.Errorf("qr.js holds %q: it draws numbers only and loads nothing", bad)
		}
	}
}

// The big screen's footer holds the guide's address and no notes:
// what a mark, a column or a dot means moved to the scoring page, and nothing was dropped.
func TestScoringPageSaysWhatTheBigScreenShows(t *testing.T) {
	web, _ := fs.Sub(webFS, "web")
	screen, err := fs.ReadFile(web, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{`id="lock-note"`, `id="leaf-note"`, `id="cost-note"`, `id="over-note"`, `id="speed-note"`, `id="notes"`,
		"Proven private:", "Low CO2:", "Over the ceiling:", "Press T"} {
		if strings.Contains(string(screen), gone) {
			t.Errorf("the big screen still holds %q", gone)
		}
	}
	// The T key and the host's warning stay on the big screen.
	for _, kept := range []string{`e.key === 't' || e.key === 'T'`, `id="host-note"`, "Streets are straight lines: the dispatch has no Routes key."} {
		if !strings.Contains(string(screen), kept) {
			t.Errorf("the big screen no longer has %q", kept)
		}
	}
	raw, err := fs.ReadFile(web, "workshop/day-board.html")
	if err != nil {
		t.Fatal(err)
	}
	page := strings.Join(strings.Fields(string(raw)), " ")
	for _, want := range []string{
		`<h2 id="screen">What the big screen shows</h2>`,
		"Proven private: a Cloud Run car only the dispatch may call. Each fare counts 1.5 times.",
		"Low CO2: a car in a region Google marks low carbon. A mark only; no points.",
		"Over the ceiling: the car keeps paying its cost and earns no fares until it is back under.",
		"The points a minute a Cloud Run car pays for its vCPU, memory and instances, with its region band under it: near, Europe or far.",
		`<tr data-if="speed"><td>Under ms</td><td>What the answer time makes of each fare.</td></tr>`,
		"A taxi carrying a passenger.",
		"Every car already on a stretch slows the next one.",
		"Google's live traffic on the map, on and off.",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("day-board.html does not say %q", want)
		}
	}
	// The three marks are the big screen's own drawings.
	for _, d := range []string{`d="M4.5 7V5a3.5 3.5 0 0 1 7 0v2h.5`, `d="M14.5 1.5C7 1.5 2.5 5 2.5 10`, `d="M8 1a7 7 0 1 0 0 14A7 7 0 0 0 8 1zM4 7h8v2H4z"`} {
		if !strings.Contains(string(screen), d) || !strings.Contains(page, d) {
			t.Errorf("the mark %q is not on both the big screen and the scoring page", d)
		}
	}
	if defaultPrivateFactor != 1.5 {
		t.Errorf("the scoring page says 1.5 times; the default is %g", defaultPrivateFactor)
	}
}
