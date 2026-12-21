package main

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// The scoring page's "Hosted taxis" section says what the game does: each rule is played first,
// then looked for on the page, as TestScoringPageMatchesTheGame does for the rest of the page.
func TestScoringPageSaysHostedTaxis(t *testing.T) {
	pages := webText(t)
	flat := strings.Join(strings.Fields(pages["web/workshop/day-board.html"]), " ")
	_, section, ok := strings.Cut(flat, `<h2 id="hosted">Hosted taxis</h2>`)
	if !ok {
		t.Fatal(`day-board.html has no section <h2 id="hosted">Hosted taxis</h2>`)
	}
	// The words as read: a link or a mark inside a sentence is not part of it.
	text := strings.Join(strings.Fields(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(section, "")), " ")
	says := func(want string) {
		t.Helper()
		if !strings.Contains(text, want) {
			t.Errorf("the Hosted taxis section does not say %q", want)
		}
	}

	// The referee's own service drives it: the taxi from the join page (no URL) is asked there.
	var mu sync.Mutex
	var paths []string
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Write([]byte(`{"action":"wait"}`))
	}))
	defer hs.Close()
	routes, _ := loadRoutes("", t.TempDir()+"/routes.json", time.Hour)
	g := NewGame(routes, "straight", 20, time.Second)
	g.client = brainClient(dialRule(true))
	g.hostedURL = hs.URL
	v, err := g.Register("Phone", "", "")
	if err != nil {
		t.Fatal(err)
	}
	g.step()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		mu.Lock()
		n := len(paths)
		mu.Unlock()
		if n > 0 {
			break
		}
	}
	mu.Lock()
	if len(paths) == 0 || paths[0] != "/t/"+v.ID+"/move" {
		t.Fatalf("the hosted taxi was asked at %v; want the hosted service's /t/%s/move", paths, v.ID)
	}
	mu.Unlock()
	says("A hosted taxi is the one you get on the join page, with no Cloud Run service of your own.")
	says("The dispatch's own service drives it. You need only a phone.")

	// You pick how it drives (change 2): its token and a strategy, and the next /move body carries it.
	if err := g.SetStrategy(v.Token, "nearest"); err != nil {
		t.Fatal(err)
	}
	g.mu.Lock()
	got := v.Settings.Strategy
	g.mu.Unlock()
	if got != "nearest" {
		t.Fatalf("strategy %q after the pick; want nearest", got)
	}
	says("You pick how it drives, on the join page or the phone view: Greedy, Nearest, Random or Sleepy. It drives the new way from its next turn.")
	for _, p := range []string{"web/join/index.html", "web/watch/index.html"} {
		if !strings.Contains(pages[p], `<script src="/join/hosted.js"></script>`) {
			t.Errorf("%s does not load the picker", p)
		}
	}

	// It pays no running cost: a minute's charge takes nothing from it, and /state gives it no cost.
	g.mu.Lock()
	v.Score = 100
	g.charge()
	g.mu.Unlock()
	if s := g.State(); v.Score != 100 || s.Vehicles[0].Cost != nil {
		t.Fatalf("a hosted taxi paid: score 100 to %d, cost on /state %+v", v.Score, s.Vehicles[0].Cost)
	}
	says("It pays no running cost.")

	// Its class is not the Cloud Run cars', and the big screen lists it apart with the mark drawn here.
	if c := g.State().Vehicles[0].Class; c != classHosted {
		t.Fatalf("class %q on /state; want %q", c, classHosted)
	}
	says("So it is not ranked with the cars on Cloud Run. The big screen lists the hosted taxis apart, under the ranking, with this mark:")
	says("On your phone, the phone view ranks your hosted taxi among the hosted taxis.")
	// It parks after 5 minutes with no page open on it, off the board but kept; a page brings it back (change 3).
	g.clock = func() time.Time { return time.Now().Add(parkAfter) }
	g.mu.Lock()
	v.Score = 77
	parked := g.park(v)
	g.mu.Unlock()
	if s := g.State().Vehicles[0]; !parked || !s.Parked || s.Score != 77 || s.Name != "Phone" {
		t.Fatalf("5 minutes with no signal: parked %v, on /state %+v", parked, s)
	}
	if err := g.Here("Phone", v.Token); err != nil {
		t.Fatal(err)
	}
	if s := g.State().Vehicles[0]; s.Parked || s.Score != 77 {
		t.Fatalf("after a page's signal: %+v; want driving, score 77", s)
	}
	says("It parks when no join page or phone view has had it open for 5 minutes. A locked phone counts as closed. A parked taxi is off the big screen.")
	says("A parked taxi keeps its name, token and score. Open the join page or the phone view again, and it drives on.")
	if parkAfter != 5*time.Minute {
		t.Errorf("parkAfter is %s; the page says 5 minutes", parkAfter)
	}

	// /watch does not draw it: on a phone it is a box with an H that nothing explains.
	const mark = `M3 1.5h10A1.5 1.5 0 0 1 14.5 3v10a1.5 1.5 0 0 1-1.5 1.5H3A1.5 1.5 0 0 1 1.5 13V3A1.5 1.5 0 0 1 3 1.5zM5 4v8h2V9h2v3h2V4H9v3H7V4z`
	for _, p := range []string{"web/index.html", "web/workshop/day-board.html"} {
		if !strings.Contains(pages[p], mark) {
			t.Errorf("%s does not draw the hosted mark", p)
		}
	}
	if !strings.Contains(section, `class="mark hosted"`) {
		t.Error("the Hosted taxis section does not show the mark")
	}
}
