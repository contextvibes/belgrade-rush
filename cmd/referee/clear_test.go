package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func clearGame(g *Game, key, hostKey string, save func()) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /game/clear", serveClear(g, hostKey, save))
	req := httptest.NewRequest("POST", "/game/clear", nil)
	if key != "" {
		req.Header.Set("X-Host-Key", key)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// With the host key it removes every taxi, hosted and with its own URL; /state is empty; the count
// is answered; the snapshot saved right after holds none, so a restart does not bring them back.
func TestClearRemovesEveryTaxiAndSaves(t *testing.T) {
	pg := newParkGame(t)
	defer pg.close()
	pg.g.Register("Phone One", "", "")
	pg.g.Register("Phone Two", "", "")
	pg.g.Register("Car", strings.TrimSuffix(pg.g.hostedURL, "/hosted")+"/car", "")
	st := fileStore{t.TempDir() + "/state.json"}
	if err := st.Save(pg.g.Snapshot()); err != nil {
		t.Fatal(err)
	}
	saves := 0
	rec := clearGame(pg.g, "k", "k", func() { saves++; st.Save(pg.g.Snapshot()) })
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"removed":3`) {
		t.Fatalf("POST /game/clear: %d %q; want 200 and removed 3", rec.Code, rec.Body.String())
	}
	if s := pg.onState(); len(s) != 0 {
		t.Fatalf("/state after: %v; want no taxi", s)
	}
	if saves != 1 {
		t.Fatalf("saved %d times; want once, right after", saves)
	}
	snap, err := st.Load()
	if err != nil || snap == nil || len(snap.Vehicles) != 0 {
		t.Fatalf("snapshot after: %+v, %v; want none", snap, err)
	}
	if n, err := pg.g.Register("Phone One", "", ""); err != nil || n == nil {
		t.Fatalf("a name is free after the clear: %v", err)
	}
}

// Without the host key, with a wrong one, or on a dispatch with no host key: 403, nothing removed, no save.
func TestClearRefused(t *testing.T) {
	pg := newParkGame(t)
	defer pg.close()
	pg.g.Register("Phone One", "", "")
	saves := 0
	for what, c := range map[string]struct{ key, host string }{
		"no key": {"", "k"}, "a wrong key": {"x", "k"}, "no host key set": {"k", ""}, "an empty key against none": {"", ""},
	} {
		if rec := clearGame(pg.g, c.key, c.host, func() { saves++ }); rec.Code != 403 {
			t.Errorf("%s: %d; want 403", what, rec.Code)
		}
	}
	if s := pg.onState(); s["Phone One"] == nil || saves != 0 {
		t.Fatalf("after refusals: %v, %d saves; want the taxi and no save", s, saves)
	}
}

// Clearing frees a car's address (one address, one taxi, fairness_test.go): the same address registers again.
func TestClearFreesCarAddresses(t *testing.T) {
	g := fairGame(t)
	if _, err := g.Register("A", "https://cabs.example.com/a", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Register("B", "https://cabs.example.com/b", ""); !errors.Is(err, errURLTaken) {
		t.Fatalf("before: err %v, want errURLTaken", err)
	}
	if n := g.Clear(); n != 1 {
		t.Fatalf("Clear removed %d; want 1", n)
	}
	if _, err := g.Register("B", "https://cabs.example.com/b", ""); err != nil {
		t.Fatalf("the address after Clear: %v; want it free", err)
	}
}
