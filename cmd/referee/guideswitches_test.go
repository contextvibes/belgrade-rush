package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// The guide says what the running referee does: config.js carries the
// speed factor, the window and the event log as they run, and each sentence about one stands in
// data-if. Each rule is played first, and then looked for on its page. e2e/tests/switches.spec.js
// has what a browser shows of it.
func TestGuideSaysTheSwitches(t *testing.T) {
	flat := map[string]string{}
	for p, s := range webText(t) {
		flat[strings.TrimPrefix(p, "web/workshop/")] = strings.Join(strings.Fields(s), " ")
	}
	says := func(page, want string) {
		t.Helper()
		if !strings.Contains(flat[page], want) {
			t.Errorf("%s does not say %q", page, want)
		}
	}
	config := func(c siteConfig) string { return siteGet(t, c, "/workshop/config.js").Body.String() }
	const minutes = `<span data-fill="window">`

	// Speed: the default rule at 500 ms, and at an answer time past the floor.
	sp := defaultSpeed()
	sp.On = true
	pg := newPricingGame(t)
	pg.g.speed = sp
	for ms, want := range map[float64]int{100: 100, 500: 60, 799: 30, 5000: 30} {
		pg.taxi.LatencyMs = ms
		if got := pg.deliver(pg.taxi, 100); got != want {
			t.Errorf("at %g ms a fare of 100 adds %d; want %d", ms, got, want)
		}
	}
	const rule = `is %smultiplied by <span data-fill="speed">a speed factor</span>. That factor never goes below <span data-fill="speedFloor">a floor</span>.`
	says("day-board.html", `<li data-if="speed">A fast answer earns more: each fare `+strings.Replace(rule, "%s", "also ", 1)+"</li>")
	says("05-tune.html", `<p data-if="speed">A fast answer earns more: each fare `+strings.Replace(rule, "%s", "", 1)+
		` It uses the answer time under <a href="#car">Is my car answering?</a>, which is smoothed over your last answers.</p>`)
	says("05-tune.html", `A faster car may take a passenger first<span data-if="speed">, and each fare pays less</span></td>`)
	says("index.html", `<span data-if="speed"> A fast answer earns more on each fare.</span></p>`)
	if c := config(siteConfig{Speed: sp}); !strings.Contains(c, `"speed":"1.1 minus your answer time in seconds"`) || !strings.Contains(c, `"speedFloor":"0.3"`) {
		t.Errorf("config.js with the speed factor on: %s", c)
	}
	sp.Base, sp.Slope = 1.2, 0.5
	if c := config(siteConfig{Speed: sp}); !strings.Contains(c, `"speed":"1.2 minus 0.5 times your answer time in seconds"`) {
		t.Errorf("config.js with other speed numbers: %s", c)
	}

	// The window of 30: points drop off, the total keeps them, a late taxi catches up, a loss shows.
	pg = rollingOn(t, 30)
	pg.deliver(pg.taxi, 100)
	wantWindow(t, pg.g, pg.taxi, 100, 1)
	pg.now = pg.now.Add(5 * time.Minute)
	pg.deliver(pg.hosted, 40)
	wantWindow(t, pg.g, pg.hosted, 40, 2)
	pg.now = pg.now.Add(25 * time.Minute)
	wantWindow(t, pg.g, pg.hosted, 40, 1)
	wantWindow(t, pg.g, pg.taxi, 0, 2)
	pg.taxi.price = &priceState{PerMin: 30}
	pg.minute()
	wantWindow(t, pg.g, pg.taxi, -30, 2)
	if s := pg.score(pg.taxi); s != 70 {
		t.Errorf("the total is %d; want 70", s)
	}
	says("day-board.html", `<span data-if="window">Each taxi has a total score: the fares it earned, minus what it costs to run. The big screen ranks the cars on Cloud Run by the points of the last `+minutes+`few</span> minutes.</span>`)
	says("day-board.html", `<span data-unless="window">The big screen ranks every car on Cloud Run by its total score:`)
	says("day-board.html", `<li data-if="window">Points older than `+minutes+`a few</span> minutes drop off the board. They stay in your total, in small type under your taxi's name.</li>`)
	says("day-board.html", `<li data-if="window">Join late and you can still catch up: after `+minutes+`a few</span> minutes in the game you are ranked on the same minutes as everyone.</li>`)
	says("day-board.html", `<li data-if="window">Points you lose count too. A car that loses more than it earns in those minutes shows a minus.</li>`)
	says("index.html", `<span data-if="window"> It ranks the points of the last `+minutes+`few</span> minutes.</span>`)
	if c := config(siteConfig{Window: 30}); !strings.Contains(c, `"window":"30"`) {
		t.Errorf("config.js with a window of 30: %s", c)
	}

	// The event log: a taxi's lines carry its game name, and what the sentence lists.
	l := newEventLog("Test Rush", "belgrade", 64)
	playEvents(t, l)
	for _, m := range drain(t, l) {
		need := map[string]string{"answer": "answer_ms", "delivery": "fare", "charge": "points"}[m["type"].(string)]
		if _, ok := m[need]; !ok || m["taxi"] != "Quick Otter" {
			t.Errorf("a line without the game name or %q: %v", need, m)
		}
	}
	says("04-join.html", `<p data-if="events">The game records your taxi's moves under its game name: its answer times, its fares and what it pays.</p>`)
	if c := config(siteConfig{Events: true}); !strings.Contains(c, `"events":"on"`) {
		t.Errorf("config.js with the event log on: %s", c)
	}

	// Off, config.js names none of them; and the referee passes on what it runs with.
	if c := config(siteConfig{Game: "X", Speed: defaultSpeed()}); c != "window.RUSH = {\"game\":\"X\"};\n" {
		t.Errorf("config.js with the three off: %s", c)
	}
	src, err := os.ReadFile("main.go")
	if err != nil || !strings.Contains(string(src), "Speed: sp, Window: rolling(*window), Events: *events})") {
		t.Errorf("main.go does not give the guide the three switches: %v", err)
	}
}

// The home page's figures are three, and so is the row they stand in: no empty fourth place.
func TestThreeFigures(t *testing.T) {
	pages := webText(t)
	const boxes = `<div><span>Steps</span><b>04</b></div><div><span>Minutes</span><b>30</b></div><div><span>Rules</span><b>03</b></div>`
	for _, p := range []string{"web/workshop/index.html", "web/style/index.html"} {
		if s := strings.Join(strings.Fields(pages[p]), " "); !strings.Contains(strings.ReplaceAll(s, "> <", "><"), boxes+"</div>") {
			t.Errorf("%s does not have the three figures, and those only", p)
		}
	}
	if !strings.Contains(pages["web/workshop/workshop.css"], ".readout { display: grid; grid-template-columns: repeat(3, 1fr);") {
		t.Error("workshop.css: the row of figures is not three wide")
	}
}
