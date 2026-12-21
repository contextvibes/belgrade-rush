package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func dismiss(g *Game, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /dismiss", serveDismiss(g))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/dismiss", strings.NewReader(body)))
	return rec
}

// The owner dismisses a hosted taxi with its token: 204, it is gone from /state and the board, its
// neighbour stays, and its name is free for a new taxi.
func TestDismissRemoves(t *testing.T) {
	pg := newParkGame(t)
	defer pg.close()
	v, _ := pg.g.Register("Leaver", "", "")
	pg.g.Register("Stayer", "", "")
	if s := pg.onState(); s["Leaver"] == nil || s["Stayer"] == nil {
		t.Fatalf("before: %v; want both taxis", s)
	}
	if rec := dismiss(pg.g, honkBody("Leaver", v.Token)); rec.Code != 204 {
		t.Fatalf("POST /dismiss: %d %q; want 204", rec.Code, rec.Body.String())
	}
	s := pg.onState()
	if s["Leaver"] != nil || s["Stayer"] == nil {
		t.Fatalf("/state after: %v; want Stayer only", s)
	}
	if again := dismiss(pg.g, honkBody("Leaver", v.Token)); again.Code != 403 {
		t.Fatalf("a second dismiss: %d; want 403, the taxi is gone", again.Code)
	}
	if n, err := pg.g.Register("Leaver", "", ""); err != nil || n.Token == v.Token {
		t.Fatalf("the name after dismissal: %v, same token %v; want a new taxi", err, n != nil && n.Token == v.Token)
	}
}

// A wrong token, another taxi's token, a name no taxi has and a taxi with its own URL are refused
// with 403 and remove nothing; a body with anything but the name and the token is 400.
func TestDismissRefused(t *testing.T) {
	pg := newParkGame(t)
	defer pg.close()
	v, _ := pg.g.Register("Phone", "", "")
	car, _ := pg.g.Register("Car", strings.TrimSuffix(pg.g.hostedURL, "/hosted")+"/car", "")
	for what, body := range map[string]string{
		"a wrong token":           honkBody("Phone", strings.Repeat("0", 32)),
		"another taxi's token":    honkBody("Phone", car.Token),
		"a name no taxi has":      honkBody("Nobody", v.Token),
		"a taxi with its own URL": honkBody("Car", car.Token),
	} {
		if rec := dismiss(pg.g, body); rec.Code != 403 {
			t.Errorf("%s: %d; want 403", what, rec.Code)
		}
	}
	for what, body := range map[string]string{
		"no token":    `{"name":"Phone"}`,
		"extra field": `{"name":"Phone","token":"` + v.Token + `","x":1}`,
		"not JSON":    `Phone`,
	} {
		if rec := dismiss(pg.g, body); rec.Code != 400 {
			t.Errorf("%s: %d; want 400", what, rec.Code)
		}
	}
	if s := pg.onState(); s["Phone"] == nil || s["Car"] == nil {
		t.Fatalf("/state after the refusals: %v; want both taxis still there", s)
	}
}
