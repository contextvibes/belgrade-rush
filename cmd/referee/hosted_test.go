package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/contextvibes/belgrade-rush/internal/brain"
)

// recorder sits in front of a brain and keeps, per path, the strategy each
// /move body carried, in order ("" for a body with no settings).
type recorder struct {
	mu   sync.Mutex
	seen map[string][]string
	next http.Handler
}

func (rc *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	var body struct {
		Settings *brain.Settings `json:"settings"`
	}
	json.Unmarshal(raw, &body)
	s := ""
	if body.Settings != nil {
		s = body.Settings.Strategy
	}
	rc.mu.Lock()
	rc.seen[r.URL.Path] = append(rc.seen[r.URL.Path], s)
	rc.mu.Unlock()
	r.Body = io.NopCloser(bytes.NewReader(raw))
	rc.next.ServeHTTP(w, r)
}

func (rc *recorder) strategies(path string) []string {
	rc.mu.Lock()
	defer rc.mu.Unlock()
	return append([]string(nil), rc.seen[path]...)
}

// TestHostedTaxisDrive, in one process: 30 hosted
// taxis, the room size, are asked through the hosted-taxi service and drive;
// one taxi's settings change reaches the service within 3 turns; and a taxi with
// its own URL is never sent settings.
func TestHostedTaxisDrive(t *testing.T) {
	const room = 30
	hosted := &recorder{seen: map[string][]string{}, next: brain.Hosted()}
	hs := httptest.NewServer(hosted)
	defer hs.Close()
	own := &recorder{seen: map[string][]string{}, next: brain.Hosted()}
	ownSrv := httptest.NewServer(own)
	defer ownSrv.Close()

	routes, _ := loadRoutes("", t.TempDir()+"/routes.json", time.Hour)
	g := NewGame(routes, "straight", 200, 800*time.Millisecond)
	g.client = brainClient(dialRule(true)) // both servers are on loopback
	g.hostedURL = hs.URL

	for i := 0; i < room; i++ {
		if _, err := g.Register(fmt.Sprintf("Hosted %02d", i), "", ""); err != nil {
			t.Fatal(err)
		}
	}
	ownV, err := g.Register("Own URL", ownSrv.URL, "")
	if err != nil {
		t.Fatal(err)
	}

	// Drive until every hosted taxi has left a landmark at least once.
	drove := map[string]bool{}
	var changed *Vehicle
	changedAt := 0
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		g.step()
		g.mu.Lock()
		for _, v := range g.order {
			if v.Class == classHosted && (v.To != "" || v.Deliveries > 0) {
				drove[v.Name] = true
			}
		}
		g.mu.Unlock()
		if changed == nil && len(drove) > 0 {
			// Change one taxi's settings once the game is moving.
			g.mu.Lock()
			changed = g.vehicles["Hosted 07"]
			g.mu.Unlock()
			changedAt = len(hosted.strategies("/t/" + changed.ID + "/move"))
			if err := g.SetSettings(changed.Name, brain.Settings{Strategy: brain.Nearest}); err != nil {
				t.Fatal(err)
			}
		}
		if len(drove) == room && changed != nil &&
			len(hosted.strategies("/t/"+changed.ID+"/move")) >= changedAt+3 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	s := g.State()
	asked, timeouts := 0, 0
	for _, v := range s.Vehicles {
		if v.Name != ownV.Name && v.Asks > 0 {
			asked++
		}
		if v.Name != ownV.Name {
			timeouts += v.Timeouts
		}
	}
	t.Logf("referee: %d hosted taxis registered, %d asked, %d drove, %d missed turns", room, asked, len(drove), timeouts)
	if len(drove) != room {
		t.Fatalf("%d of %d hosted taxis drove; want all", len(drove), room)
	}

	got := hosted.strategies("/t/" + changed.ID + "/move")
	after := got[changedAt:]
	t.Logf("%s: %d turns before the change, the next ones carried %v", changed.Name, changedAt, after)
	turn := -1
	for i, st := range after {
		if st == brain.Nearest {
			turn = i + 1
			break
		}
	}
	if turn < 1 || turn > 3 {
		t.Fatalf("the settings change reached the hosted service at turn %d after it; want within 3", turn)
	}
	t.Logf("settings change seen at turn %d after it", turn)
	for _, st := range got[:changedAt] {
		if st != brain.Greedy {
			t.Fatalf("before the change a turn carried %q; want %q, the default", st, brain.Greedy)
		}
	}

	for path, sts := range own.seen {
		for _, st := range sts {
			if st != "" {
				t.Fatalf("%s: a taxi with its own URL was sent settings %q", path, st)
			}
		}
	}
	if len(own.seen) == 0 {
		t.Fatal("the taxi with its own URL was never asked")
	}
}

// TestSetSettings: only a hosted taxi has settings, and only a known strategy is taken.
func TestSetSettings(t *testing.T) {
	g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	g.Register("Phone", "", "")
	g.Register("Car", "https://car.example", "")
	if err := g.SetSettings("Phone", brain.Settings{Strategy: brain.Random}); err != nil {
		t.Fatal(err)
	}
	if got := g.vehicles["Phone"].Settings.Strategy; got != brain.Random {
		t.Fatalf("strategy %q, want %q", got, brain.Random)
	}
	if err := g.SetSettings("Phone", brain.Settings{Strategy: "teleport"}); err == nil {
		t.Fatal("an unknown strategy was taken")
	}
	if err := g.SetSettings("Car", brain.Settings{Strategy: brain.Random}); err == nil {
		t.Fatal("a taxi with its own URL took settings")
	}
	// Settings survive a restart.
	g2 := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	g2.Restore(g.Snapshot())
	if got := g2.vehicles["Phone"].Settings.Strategy; got != brain.Random {
		t.Fatalf("restored strategy %q, want %q", got, brain.Random)
	}
}
