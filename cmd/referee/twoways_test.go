package main

import (
	"io/fs"
	"strings"
	"testing"
)

// The room's two ways in. The big screen shows the phone's way in
// (the QR code of the join page: a hosted taxi) apart from the laptop's (the guide's address,
// typed: deploy your own taxi), each with a drawn mark, a name and one line. The page each lands
// on says so when the other device lands on it, and links the other way in. e2e/tests/two-ways.spec.js
// checks the same in a browser.
func TestTwoWaysIn(t *testing.T) {
	web, _ := fs.Sub(webFS, "web")
	read := func(name string) string {
		b, err := fs.ReadFile(web, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	section := func(s, open, close string) string {
		i := strings.Index(s, open)
		if i < 0 {
			return ""
		}
		j := strings.Index(s[i:], close)
		if j < 0 {
			return s[i:]
		}
		return s[i : i+j]
	}

	screen := read("index.html")
	phone := section(screen, `<div class="way" id="way-phone">`, `<div class="way" id="way-laptop">`)
	laptop := section(screen, `<div class="way" id="way-laptop">`, `<script`)
	if phone == "" || laptop == "" {
		t.Fatal("the big screen's footer no longer has the phone's way in and the laptop's, in that order")
	}
	for _, want := range []string{`<p class="way-head"><svg`, `</svg>Phone</p>`, `id="room-qr"`, "Scan: a hosted taxi in a minute"} {
		if !strings.Contains(phone, want) {
			t.Errorf("the phone's way in has no %q", want)
		}
	}
	for _, want := range []string{`<p class="way-head"><svg`, `</svg>Laptop</p>`, `id="join"`, "Follow the guide: your own taxi on Cloud Run"} {
		if !strings.Contains(laptop, want) {
			t.Errorf("the laptop's way in has no %q", want)
		}
	}
	if strings.Contains(laptop, "room-qr") {
		t.Error("the laptop's way in holds the QR code: it must not need a phone")
	}
	// The laptop's address lands on the guide: <host>/w/<code> behind a join code, which carries the
	// code to the guide, else the guide's path.
	if !strings.Contains(screen, "document.getElementById('join').textContent = code ? `${location.host}/w/${encodeURIComponent(code)}` : `${location.host}/workshop/`;") {
		t.Error("the big screen no longer gives the laptop an address that lands on the guide")
	}

	// The two ways in are on the intro: the room joins from the first
	// screen, and the main screen keeps one small line, the address and the join code, and no QR
	// code. e2e/tests/intro.spec.js checks the same in a browser.
	intro := section(screen, `<section id="intro"`, `</section>`)
	main := section(screen, `<div id="main" hidden>`, `<script`)
	if !strings.Contains(intro, `id="way-phone"`) || !strings.Contains(intro, `id="way-laptop"`) || !strings.Contains(intro, `id="intro-next"`) {
		t.Error("the intro no longer holds the two ways in and its Next button")
	}
	if main == "" || strings.Contains(main, "room-qr") || strings.Contains(main, "way-phone") {
		t.Error("the main screen holds the QR code or a way in: they are the intro's")
	}
	for _, want := range []string{`id="foot-join"`, `id="foot-code"`, `id="to-intro"`} {
		if !strings.Contains(main, want) {
			t.Errorf("the main screen's line has no %q", want)
		}
	}

	join, js := read("join/index.html"), read("join/join.js")
	note := section(join, `id="on-laptop"`, `</div>`)
	if !strings.Contains(note, "On a laptop?") || !strings.Contains(note, `<a href="/workshop/">`) {
		t.Errorf("the join page's note for a laptop does not say so and link the guide: %q", note)
	}
	// A laptop at more than a phone's width chooses at the gate; a
	// narrow laptop window keeps the note; a phone, by the same test as before, sees neither.
	for _, want := range []string{"const LAPTOP = matchMedia('(hover: hover) and (pointer: fine)').matches;",
		"const GATED = LAPTOP && matchMedia('(min-width: 641px)').matches;", "$('on-laptop').hidden = !LAPTOP || GATED;"} {
		if !strings.Contains(js, want) {
			t.Errorf("join.js no longer shows the laptop's note and gate on a laptop alone: no %q", want)
		}
	}

	guide, wjs := read("workshop/index.html"), read("workshop/workshop.js")
	note = section(guide, `id="on-phone"`, `</div>`)
	if !strings.Contains(note, "On a phone?") || !strings.Contains(note, "needs a laptop") || !strings.Contains(note, `<a href="../join">`) {
		t.Errorf("the guide's note for a phone does not say so and link the join page: %q", note)
	}
	if !strings.Contains(wjs, `note.hidden = !matchMedia('(hover: none) and (pointer: coarse)').matches;`) {
		t.Error("workshop.js no longer shows the phone's note on a phone alone")
	}
}
