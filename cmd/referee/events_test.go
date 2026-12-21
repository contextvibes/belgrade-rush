package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// drain writes what is in l's buffer, the way run does, and returns the lines.
func drain(t *testing.T, l *eventLog) []map[string]any {
	t.Helper()
	var buf bytes.Buffer
	close(l.ch)
	l.run(&buf)
	l.ch = make(chan event, cap(l.ch))
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n") {
		if line == "" {
			continue
		}
		m := map[string]any{}
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("not one JSON object a line: %v: %q", err, line)
		}
		out = append(out, m)
	}
	return out
}

func keys(m map[string]any) string {
	k := make([]string, 0, len(m))
	for s := range m {
		k = append(k, s)
	}
	sort.Strings(k)
	return strings.Join(k, " ")
}

// playEvents plays the same few turns on a pricing game: three answers, a delivery, a minute.
// It returns what a player or a log reader could see of them.
func playEvents(t *testing.T, l *eventLog) (*pricingGame, string) {
	t.Helper()
	pg := newPricingGame(t)
	g := pg.g
	g.events = l
	pg.read()
	brain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok/move":
			fmt.Fprintf(w, `{"action":"goto","landmark":%q}`, landmarks[2].ID)
		case "/text/move":
			fmt.Fprint(w, "hello")
		default:
			http.Error(w, "secret-error-text", 503)
		}
	}))
	defer brain.Close()
	g.client = brain.Client()
	g.mu.Lock()
	pg.taxi.Name, pg.taxi.At, pg.taxi.Score, pg.taxi.proven = "Quick Otter", landmarks[0].ID, 50, true
	g.mu.Unlock()
	for _, path := range []string{"/bad", "/text", "/ok"} {
		g.ask(pg.taxi, brain.URL+path, []byte("{}"))
	}
	g.mu.Lock()
	if pg.taxi.To != landmarks[2].ID {
		t.Fatalf("the taxi goes to %q", pg.taxi.To)
	}
	pg.taxi.Carrying = &Passenger{ID: "p", From: landmarks[0].ID, To: landmarks[2].ID, Fare: 11}
	pg.taxi.Arrive, pg.taxi.lastAsk, pg.taxi.pending = time.Now().Add(-time.Second), time.Now(), true
	g.mu.Unlock()
	g.step()
	pg.minute()
	v := pg.taxi
	return pg, fmt.Sprint(v.Score, v.Deliveries, v.Timeouts, v.Asks, v.CostPaid, v.At, v.To, len(pg.lines), pg.lines)
}

// Off, the referee scores and logs as before: no event log, nothing on stdout, and the same
// score, counters and log lines as the same turns with it on.
func TestEventsOffIsAsBefore(t *testing.T) {
	routes, _ := loadRoutes("", t.TempDir()+"/routes.json", time.Hour)
	if g := NewGame(routes, "straight", 20, time.Second); g.events != nil {
		t.Fatal("a new game has an event log; want it off")
	}
	src, err := os.ReadFile("main.go")
	if err != nil || !strings.Contains(string(src), `flag.Bool("events", envBool("RUSH_EVENTS", false),`) {
		t.Fatalf("main.go: -events is not off by default: %v", err)
	}
	stdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	_, off := playEvents(t, nil)
	os.Stdout = stdout
	w.Close()
	if b, _ := io.ReadAll(r); len(b) != 0 {
		t.Fatalf("off, stdout got %q", b)
	}
	_, on := playEvents(t, newEventLog("Test Rush", "belgrade", 64))
	if off != on {
		t.Fatalf("the turns differ:\noff %s\non  %s", off, on)
	}
	if !strings.HasPrefix(off, "52 1 2 3 15") { // 50 + 11 × 1.5 = 16.5, 17; minus 15
		t.Fatalf("the turns: %s; want score 52, 1 delivery, 2 missed, 3 asks, 15 paid", off)
	}
}

// On, each type is one JSON line with exactly the fields docs/hosting.md documents.
func TestEventsSchema(t *testing.T) {
	l := newEventLog("Test Rush", "belgrade", 64)
	playEvents(t, l)
	got := drain(t, l)
	common := map[string]any{"schema": 1.0, "game": "Test Rush", "city": "belgrade",
		"taxi": "Quick Otter", "class": "own_url", "region": "europe-west4", "private": true}
	from, to := landmarks[0].ID, landmarks[2].ID
	want := []map[string]any{
		{"type": "answer", "ok": false, "missed": "http_503", "at": from, "score": 50.0, "region": nil, "private": false},
		{"type": "answer", "ok": false, "missed": "not_json", "at": from, "score": 50.0, "region": nil, "private": false},
		{"type": "answer", "ok": true, "move": "goto", "at": from, "to": to, "score": 50.0, "region": nil, "private": false},
		{"type": "delivery", "from": from, "dest": to, "fare": 11.0, "paid": 17.0, "private_factor": 1.5, "speed_factor": 1.0, "over_ceiling": false, "score": 67.0},
		{"type": "charge", "points": 15.0, "per_min": 15.0, "vcpu": 1.0, "gib": 0.5, "instances": 3.0, "band": "near",
			"readable": true, "over": false, "score": 52.0},
	}
	if len(got) != len(want) {
		t.Fatalf("%d lines; want %d: %v", len(got), len(want), got)
	}
	for i, w := range want {
		for k, v := range common {
			if _, ok := w[k]; !ok {
				w[k] = v
			}
		}
		g := got[i]
		for _, k := range []string{"time", "answer_ms", "smoothed_ms"} { // measured, not set
			v, ok := g[k]
			if ok != (k == "time" || w["type"] == "answer") {
				t.Errorf("line %d: %q present is %v", i, k, ok)
			}
			if s, isText := v.(string); k == "time" {
				if _, err := time.Parse(time.RFC3339Nano, s); !isText || err != nil {
					t.Errorf("line %d: time %v", i, v)
				}
			}
			delete(g, k)
		}
		for k, v := range w {
			if v == nil { // an answer from an address that is not the taxi's has no region
				delete(w, k)
			}
		}
		if !reflect.DeepEqual(g, w) {
			t.Errorf("line %d:\n got %v\nwant %v", i, g, w)
		}
	}
}

// The tables of docs/hosting.md name every field of every type, and no other.
func TestEventsReadmeHasEveryField(t *testing.T) {
	b, err := os.ReadFile("../../docs/hosting.md")
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(string(b), "## The event log")
	if !ok {
		t.Fatal("docs/hosting.md has no section The event log")
	}
	section, _, _ := strings.Cut(after, "\n## ")
	var fields func(reflect.Type) []string
	fields = func(ty reflect.Type) (out []string) {
		for i := 0; i < ty.NumField(); i++ {
			f := ty.Field(i)
			if f.Anonymous {
				out = append(out, fields(f.Type.Elem())...)
				continue
			}
			out = append(out, strings.Split(f.Tag.Get("json"), ",")[0])
		}
		return out
	}
	names := fields(reflect.TypeOf(event{}))
	for _, n := range names {
		if strings.Count(section, "\n| `"+n+"` |") != 1 {
			t.Errorf("docs/hosting.md § The event log has no one row for %q", n)
		}
	}
	if rows := strings.Count(section, "\n| `"); rows != len(names) {
		t.Errorf("docs/hosting.md § The event log has %d rows for %d fields", rows, len(names))
	}
}

// No line carries an address, a project number, a token, the join code, an error text, anything a
// brain sent, or a name that is not a generated one.
func TestEventsNameNoSecret(t *testing.T) {
	l := newEventLog("Test Rush", "belgrade", 256)
	pg, _ := playEvents(t, l)
	g := pg.g
	v := pg.taxi
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"action":"evil-action-text","passenger":"evil-passenger","landmark":"evil-landmark"}`)
	}))
	g.client = evil.Client()
	body := []byte(`{"code":"room-joincode"}`)
	for _, url := range []string{evil.URL, taxiURL, "https://my-taxi-000000000000.jan-jansen.run.app"} {
		g.mu.Lock()
		v.URL, v.To, v.Name = url, "", "Jan Jansen" // as an old snapshot could bring it back
		g.mu.Unlock()
		g.ask(v, url, body)
		pg.deliver(v, 10)
		pg.minute()
	}
	evil.Close()
	g.ask(v, evil.URL, body) // no answer: the error text holds the address
	// A service that cannot be read: the reason can name a project.
	g.mu.Lock()
	v.price.Readable, v.price.Why = false, "service not read: projects/000000000000 denied"
	g.mu.Unlock()
	pg.minute()
	g.ask(pg.hosted, evil.URL+"/t/v2", body)

	got := drain(t, l)
	if len(got) < 15 {
		t.Fatalf("only %d lines", len(got))
	}
	all, _ := json.Marshal(got)
	for _, bad := range []string{"://", "run.app", "000000000000", "127.0.0.1", "localhost", "joincode", "evil", "jansen", "Jansen",
		"secret", "denied", "my-taxi", v.Token, pg.hosted.Token} {
		if strings.Contains(string(all), bad) {
			t.Errorf("a line carries %q", bad)
		}
	}
	classes := map[string]bool{}
	for _, m := range got {
		classes[m["class"].(string)] = true
	}
	if !classes[classHosted] || !classes["own_url"] || len(classes) != 2 {
		t.Errorf("classes %v", classes)
	}
}

type blockedWriter struct{ in, free chan struct{} }

func (b *blockedWriter) Write(p []byte) (int, error) {
	select {
	case b.in <- struct{}{}:
	default:
	}
	<-b.free
	return len(p), nil
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk on fire") }

// A writer that blocks holds nothing up: the game's calls go on, and what does not fit is counted.
func TestEventsBlockedWriter(t *testing.T) {
	l := newEventLog("g", "c", 8)
	w := &blockedWriter{in: make(chan struct{}, 1), free: make(chan struct{})}
	pg := newPricingGame(t)
	pg.read()
	pg.g.events = l
	done := make(chan struct{})
	go func() { l.run(w); close(done) }()
	pg.deliver(pg.taxi, 10)
	<-w.in // the writer has the first event and hangs
	const more = 200
	played := make(chan struct{})
	go func() {
		for i := 0; i < more; i++ {
			pg.deliver(pg.taxi, 10)
		}
		close(played)
	}()
	select {
	case <-played:
	case <-time.After(10 * time.Second):
		t.Fatal("the game waits for the log")
	}
	if got := pg.score(pg.taxi); got != 10*(more+1) {
		t.Errorf("score %d; want %d", got, 10*(more+1))
	}
	if got := l.lost.Load(); got != more-8 {
		t.Errorf("%d lost; want %d", got, more-8)
	}
	if want := "events: 0 lines written, 192 lost, 8 waiting"; l.report() != want {
		t.Errorf("report %q; want %q", l.report(), want)
	}
	close(w.free)
	close(l.ch)
	<-done
	if l.written.Load() != 9 {
		t.Errorf("%d written after the writer came back; want 9", l.written.Load())
	}
}

// A writer that fails loses lines, counts them, and goes on.
func TestEventsFailingWriter(t *testing.T) {
	l := newEventLog("g", "c", 64)
	pg := newPricingGame(t)
	pg.read()
	pg.g.events = l
	for i := 0; i < 5; i++ {
		if got := pg.deliver(pg.taxi, 10); got != 10 {
			t.Fatalf("a fare of 10 added %d", got)
		}
	}
	close(l.ch)
	l.run(failingWriter{})
	if l.lost.Load() != 5 || l.written.Load() != 0 {
		t.Errorf("%s; want 5 lost", l.report())
	}
}

// A closed stdout does not end the process: Go's default for a broken pipe on stdout is to die.
func TestEventsClosedStdout(t *testing.T) {
	if os.Getenv("EVENTS_CLOSED_STDOUT") == "1" {
		l := startEvents("g", "c")
		for i := 0; i < 5; i++ {
			l.add(event{Type: "answer"})
		}
		for i := 0; i < 200 && l.lost.Load() < 5; i++ {
			time.Sleep(10 * time.Millisecond)
		}
		fmt.Fprintln(os.Stderr, l.report())
		os.Exit(0)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	cmd := exec.Command(os.Args[0], "-test.run=TestEventsClosedStdout$")
	cmd.Env = append(os.Environ(), "EVENTS_CLOSED_STDOUT=1")
	var errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = w, &errOut
	err = cmd.Run()
	w.Close()
	if err != nil || !strings.Contains(errOut.String(), "0 lines written, 5 lost") {
		t.Fatalf("with a closed stdout: %v, %q; want 5 lost and a clean exit", err, errOut.String())
	}
}

// The speed factor, the window and the event log, each on and off: one delivery and one charge,
// a minute apart. What the events say, the score and the window's boxes are the same numbers.
// The charge is more than the taxi has left with the speed factor on, so it takes what is there.
func TestSpeedWindowEventsTogether(t *testing.T) {
	for i := range 8 {
		speed, window, events := i&1 != 0, i&2 != 0, i&4 != 0
		t.Run(fmt.Sprintf("speed=%v,window=%v,events=%v", speed, window, events), func(t *testing.T) {
			pg := newPricingGame(t)
			g := pg.g
			g.clock = func() time.Time { return pg.now }
			g.speed.On = speed
			if window {
				g.window = 10
			}
			if events {
				g.events = newEventLog("Test Rush", "belgrade", 64)
			}
			pg.read()
			g.mu.Lock()
			pg.taxi.Score, pg.taxi.proven, pg.taxi.LatencyMs = 2, true, 500 // the 2 is from before the window
			g.mu.Unlock()
			first := minuteOf(pg.now)

			paid, taken, factor := 18, 15, 1.0 // 12 × 1.5; testPricing's 15 a minute
			if speed {
				paid, taken, factor = 11, 13, 0.6 // 12 × 1.5 × (1.1 - 0.5) = 10.8; and 2 + 11 is all there is
			}
			if got := pg.deliver(pg.taxi, 12); got != paid {
				t.Errorf("the delivery adds %d; want %d", got, paid)
			}
			pg.now = pg.now.Add(time.Minute)
			pg.minute()
			if want := 2 + paid - taken; pg.taxi.Score != want {
				t.Errorf("score %d; want %d", pg.taxi.Score, want)
			}

			var boxes []scoreBox
			if window {
				boxes = []scoreBox{{first, paid}, {first + 1, -taken}}
				wantPlace := 1
				if paid < taken { // below zero, so under the hosted taxi, which did nothing
					wantPlace = 2
				}
				wantWindow(t, g, pg.taxi, paid-taken, wantPlace)
			}
			if !reflect.DeepEqual(pg.taxi.boxes, boxes) {
				t.Errorf("boxes %v; want %v", pg.taxi.boxes, boxes)
			}

			if !events {
				if g.events != nil {
					t.Error("an event log, and it is off")
				}
				return
			}
			got := drain(t, g.events)
			if len(got) != 2 || got[0]["type"] != "delivery" || got[1]["type"] != "charge" {
				t.Fatalf("the events: %v; want a delivery and a charge", got)
			}
			for j, want := range []map[string]float64{
				{"fare": 12, "paid": float64(paid), "private_factor": 1.5, "speed_factor": factor, "score": float64(2 + paid)},
				{"points": float64(taken), "per_min": 15, "score": float64(2 + paid - taken)},
			} {
				for k, w := range want {
					if f, ok := got[j][k].(float64); !ok || math.Abs(f-w) > 1e-9 {
						t.Errorf("%s: %s is %v; want %v", got[j]["type"], k, got[j][k], w)
					}
				}
			}
		})
	}
}

func TestDeployEventsSwitch(t *testing.T) {
	gcloud := func(out string) string { // the commands, without the head lines
		var keep []string
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "+ ") {
				keep = append(keep, l)
			}
		}
		return strings.Join(keep, "\n")
	}
	off, err, _ := runScript(t, "deploy-referee.sh", projectEnv, "--dry-run")
	if err != nil || strings.Contains(off, "RUSH_EVENTS") || !strings.Contains(off, "events:  off") {
		t.Fatalf("without EVENTS: %v\n%s", err, off)
	}
	on, err, calls := runScript(t, "deploy-referee.sh", append([]string{"EVENTS=1"}, projectEnv...), "--dry-run")
	if err != nil || !strings.Contains(on, "events:  on") || strings.Count(on, ",RUSH_EVENTS=1") != 1 {
		t.Fatalf("EVENTS=1: %v\n%s", err, on)
	}
	if a, b := gcloud(off), strings.Replace(gcloud(on), ",RUSH_EVENTS=1", "", 1); a != b || a == "" {
		t.Errorf("EVENTS=1 changes more than the one value:\noff\n%s\non\n%s", a, b)
	}
	if strings.TrimSpace(calls) != "gcloud config get-value account" {
		t.Errorf("dry run called more than the account read:\n%s", calls)
	}
	out, err, _ := runScript(t, "deploy-referee.sh", append([]string{"EVENTS=yes"}, projectEnv...), "--dry-run")
	if err == nil || !strings.Contains(out, "EVENTS is 0 or 1") {
		t.Errorf("EVENTS=yes was not refused:\n%s", out)
	}
}
