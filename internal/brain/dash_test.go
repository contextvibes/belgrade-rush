package brain

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func post(t *testing.T, base, body string) {
	t.Helper()
	res, err := http.Post(base+"/move", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
}

func readDash(t *testing.T, base string) dashJSON {
	t.Helper()
	res, err := http.Get(base + "/dash.json")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var d dashJSON
	if err := json.NewDecoder(res.Body).Decode(&d); err != nil {
		t.Fatal(err)
	}
	return d
}

// TestCarShowsWhatItWasAsked: the car keeps the referee's row and its own last asks, newest first,
// at most keepAsks of them, and the referee's privacy probe is not one of them.
func TestCarShowsWhatItWasAsked(t *testing.T) {
	srv := httptest.NewServer(Car(Greedy))
	defer srv.Close()

	if d := readDash(t, srv.URL); d.Asked != 0 || d.Dash != nil || len(d.Asks) != 0 {
		t.Fatalf("before any ask: %+v", d)
	}
	post(t, srv.URL, `{"you":{"id":"probe","name":"probe","at":""},"passengers":[]}`)
	if d := readDash(t, srv.URL); d.Asked != 0 || d.Name != "" {
		t.Fatalf("the probe counted as an ask: %+v", d)
	}

	for i := 0; i < keepAsks+3; i++ {
		post(t, srv.URL, `{"you":{"id":"v1","name":"Zesty Narwhal","at":"A"},"passengers":[{"id":"p1","from":"A","to":"B","fare":9}],`+
			`"travel_s":{"B":5},"dash":{"score":42,"rank":2,"of":5,"deliveries":3,"asks":7,"missed":1,"why":{"http_503":1},`+
			`"cost":{"per_min":25,"band":"near","readable":true},"cost_paid":50,"recent":[{"at":"2026-12-12T10:00:00Z","kind":"missed","what":"http_503"}]}}`)
	}
	d := readDash(t, srv.URL)
	if d.Name != "Zesty Narwhal" || d.Asked != keepAsks+3 || len(d.Asks) != keepAsks {
		t.Fatalf("name %q, asked %d, kept %d", d.Name, d.Asked, len(d.Asks))
	}
	if d.Dash == nil || d.Dash.Score != 42 || d.Dash.Rank != 2 || d.Dash.Of != 5 || d.Dash.Why["http_503"] != 1 ||
		d.Dash.Cost == nil || d.Dash.Cost.PerMin != 25 || d.Dash.CostPaid != 50 || len(d.Dash.Recent) != 1 {
		t.Fatalf("the referee's row did not come through: %+v", d.Dash)
	}
	if a := d.Asks[0]; a.Landmark != "A" || a.Passengers != 1 || a.Answer.Action != "pickup" || a.Answer.Passenger != "p1" {
		t.Fatalf("the last ask and its answer: %+v", a)
	}
	if !d.Asks[0].At.After(d.Asks[len(d.Asks)-1].At) && !d.Asks[0].At.Equal(d.Asks[len(d.Asks)-1].At) {
		t.Fatal("asks are not newest first")
	}
}

// TestCarServesItsPage: GET / is the page, and only /, so POST /move and an unknown path keep their answers.
func TestCarServesItsPage(t *testing.T) {
	srv := httptest.NewServer(Car(Greedy))
	defer srv.Close()
	res, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("GET /: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if strings.Contains(string(dashPage), "innerHTML") {
		t.Fatal("the page writes text the referee or a caller sent as HTML")
	}
	if res, _ := http.Get(srv.URL + "/nope"); res.StatusCode != 404 {
		t.Fatalf("GET /nope: %d", res.StatusCode)
	}
}
