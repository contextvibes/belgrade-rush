package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The scoring page says what the game does today: each rule on it is
// played first, through step, charge and ask, and then looked for on the page. This is the game with
// the speed factor, the window and the event log off; TestGuideSaysTheSwitches has them on.
func TestScoringPageMatchesTheGame(t *testing.T) {
	flat := map[string]string{}
	for p, s := range webText(t) {
		flat[p] = strings.Join(strings.Fields(s), " ")
	}
	page := flat["web/workshop/day-board.html"]
	says := func(want string) {
		t.Helper()
		if !strings.Contains(page, want) {
			t.Errorf("day-board.html does not say %q", want)
		}
	}

	pg := newPricingGame(t)
	pg.read()
	if got := pg.deliver(pg.taxi, 10); got != 10 {
		t.Fatalf("a fare of 10 added %d", got)
	}
	says("total score: the fares it earned, minus what it costs to run")
	says("Each passenger you deliver adds a fare.")

	// A longer drive pays more: the fares step puts up follow the drive's duration.
	pg.g.mu.Lock()
	pg.g.passengers = map[string]*Passenger{}
	pg.g.mu.Unlock()
	pg.g.step()
	pg.g.mu.Lock()
	seen := 0
	for _, p := range pg.g.passengers {
		seen++
		if want := max(5, int(pg.g.route(p.From, p.To).Dur/10)); p.Fare != want {
			t.Errorf("%s to %s: fare %d; want %d, from the drive's duration", p.From, p.To, p.Fare, want)
		}
	}
	pg.g.mu.Unlock()
	if seen == 0 {
		t.Fatal("step put up no passenger")
	}
	says("A longer drive pays more.")

	before := pg.score(pg.taxi)
	pg.g.mu.Lock()
	pg.taxi.Score = before + 100
	pg.g.mu.Unlock()
	pg.minute()
	if paid := before + 100 - pg.score(pg.taxi); paid != 15 || chargeEvery != time.Minute {
		t.Fatalf("a minute cost %d, taken every %s; want 15 a minute", paid, chargeEvery)
	}
	says("A car on Cloud Run pays its running cost every minute, for its vCPU, memory, instances and region.")
	pg.g.mu.Lock()
	pg.taxi.Score = 5
	pg.g.mu.Unlock()
	pg.minute()
	if s := pg.score(pg.taxi); s != 0 {
		t.Fatalf("score 5 paying 15: %d; want 0", s)
	}
	says("Your total score never goes below zero.")

	pg.set("1", 4) // over testPricing's 3 instances
	pg.now = pg.now.Add(defaultReadEvery)
	pg.read()
	pg.g.mu.Lock()
	pg.taxi.Score = 100
	pg.g.mu.Unlock()
	added := pg.deliver(pg.taxi, 10)
	pg.minute()
	if s := pg.score(pg.taxi); added != 0 || s != 80 {
		t.Fatalf("over the ceiling: a fare added %d, then score %d; want 0, then 80 (it pays 20)", added, s)
	}
	says("Above the ceiling your fares add nothing, and you still pay.")
	pg.set("1", 3)
	pg.now = pg.now.Add(defaultReadEvery)
	pg.read()
	if got := pg.deliver(pg.taxi, 10); got != 10 {
		t.Fatalf("under the ceiling again, a fare of 10 added %d", got)
	}
	says("You earn again once the dispatch sees a smaller car.")

	pg.g.mu.Lock()
	pg.taxi.proven = true
	pg.g.mu.Unlock()
	if got := pg.deliver(pg.taxi, 10); got != int(10*defaultPrivateFactor) {
		t.Fatalf("proven private, a fare of 10 added %d", got)
	}
	says(fmt.Sprintf("on Cloud Run earns %g times each fare, once the dispatch has proven it", defaultPrivateFactor))

	// A missed turn: no points, and the next question is a second later.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 500) }))
	defer bad.Close()
	pg.g.client = bad.Client()
	before, missed := pg.score(pg.taxi), pg.taxi.Timeouts
	pg.g.ask(pg.taxi, bad.URL, []byte("{}"))
	if got := pg.score(pg.taxi); got != before || pg.taxi.Timeouts != missed+1 {
		t.Fatalf("a missed turn: score %d to %d, missed %d to %d", before, got, missed, pg.taxi.Timeouts)
	}
	says("costs about a second of waiting, and no points")

	// No page names the board by its code name or spells a window out, and none is marked as planned.
	for p, s := range flat {
		if !strings.HasPrefix(p, "web/workshop/") {
			continue
		}
		for _, gone := range []string{"rolling", "60-minute", "60 minutes", "last hour", "not built yet", "planned: true"} {
			if strings.Contains(strings.ToLower(s), gone) {
				t.Errorf("%s still says %q", p, gone)
			}
		}
	}
}

// The home title speaks of one taxi, as one registration is one, and the menu item says what its page is for
// .
func TestHomeTitleAndMenuItem(t *testing.T) {
	pages := webText(t)
	for _, w := range []struct{ page, want, gone string }{
		{"index.html", "<h1>Put your taxi on the streets in <span>30&nbsp;minutes</span></h1>", "your taxis on the streets"},
		{"workshop.js", "title: 'Write your own car', short: 'Write a car',", "Your own car"},
	} {
		s := pages["web/workshop/"+w.page]
		if !strings.Contains(s, w.want) || strings.Contains(s, w.gone) {
			t.Errorf("%s: want %q and not %q", w.page, w.want, w.gone)
		}
	}
	// The top bar has no "My car" button; the panel it led to stays, and so do the links to it.
	for p, s := range pages {
		if strings.HasPrefix(p, "web/workshop/") && (strings.Contains(s, "My car") || strings.Contains(s, "mycar")) {
			t.Errorf("%s still has the My car button", p)
		}
	}
	if !strings.Contains(pages["web/workshop/workshop.js"], "rail.id = 'car'") {
		t.Error("workshop.js has no panel #car")
	}
	for _, p := range []string{"04-join.html", "06-ai.html", "troubleshooting.html"} {
		if !strings.Contains(pages["web/workshop/"+p], `href="#car"`) {
			t.Errorf("%s does not link to #car", p)
		}
	}
}
