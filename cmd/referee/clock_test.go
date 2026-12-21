package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// testLunch is the set lunch time the tests use, 2030-01-05 11:45 UTC (12:45 at +01:00).
var testLunch = time.Date(2030, 1, 5, 11, 45, 0, 0, time.UTC)

// clockAt is a lunch clock set to testLunch on a hand-moved time, two days before at
// 14:00 UTC, and the time's hand.
func clockAt() (*lunchClock, *time.Time) {
	now := time.Date(2030, 1, 3, 14, 0, 0, 0, time.UTC)
	c := newLunchClock(testLunch)
	c.now = func() time.Time { return now }
	return c, &now
}

// TestLunchIsASetting: -lunch is a clock time on -event-day in -event-zone (today there when no
// day is given), or a whole time; anything else is refused. The default names no day.
func TestLunchIsASetting(t *testing.T) {
	belgrade, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2030, 1, 3, 23, 30, 0, 0, time.UTC) // already the 4th in Belgrade
	for _, c := range []struct {
		lunch, day string
		zone       *time.Location
		want       time.Time
	}{
		{"12:45", "2030-01-05", belgrade, testLunch},
		{"12:45", "", belgrade, time.Date(2030, 1, 4, 11, 45, 0, 0, time.UTC)},
		{"12:30", "", time.UTC, time.Date(2030, 1, 3, 12, 30, 0, 0, time.UTC)},
		{"9:05", "2030-07-01", belgrade, time.Date(2030, 7, 1, 7, 5, 0, 0, time.UTC)}, // summer: +02:00
		{"2030-01-05T12:45:00+01:00", "", time.UTC, testLunch},
	} {
		got, err := lunchAt(c.lunch, c.day, c.zone, now)
		if err != nil || !got.Equal(c.want) || got.Location() != time.UTC { // UTC, as GET /clock sends it
			t.Errorf("lunch %q day %q in %s: %s %v, want %s", c.lunch, c.day, c.zone, got, err, c.want)
		}
	}
	for _, bad := range []struct{ lunch, day string }{{"noon", ""}, {"25:00", ""}, {"12:45", "5 January"}, {"2030-01-05 12:45", ""}} {
		if _, err := lunchAt(bad.lunch, bad.day, time.UTC, now); err == nil {
			t.Errorf("lunch %q day %q was taken", bad.lunch, bad.day)
		}
	}
	if !clockTime.MatchString(defaultLunchClock) {
		t.Errorf("the default lunch %q is not a clock time", defaultLunchClock)
	}
	for in, want := range map[string]string{"": "", "12:00": "12:00", "11:00 14:00": "11:00,14:00", "11:00,14:00": "11:00,14:00"} {
		if got, err := startTimes(in); err != nil || got != want {
			t.Errorf("starts %q: %q %v, want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"9:00", "12:60", "noon", "12:00;14:00"} {
		if _, err := startTimes(bad); err == nil {
			t.Errorf("starts %q was taken", bad)
		}
	}
}

// TestLunchCountsDown: the seconds left are by the referee's clock, and at and after lunch they
// go below zero: nothing stops, nothing resets, the clock just reads past it.
func TestLunchCountsDown(t *testing.T) {
	c, now := clockAt()
	if v := c.view(); !v.Lunch.Equal(testLunch) || v.Left != (45*time.Hour+45*time.Minute).Seconds() {
		t.Fatalf("two days before, 14:00 UTC: %+v, want 45 h 45 min to lunch", v)
	}
	*now = testLunch.Add(-90 * time.Second)
	if v := c.view(); v.Left != 90 {
		t.Fatalf("90 s before: %+v", v)
	}
	*now = testLunch
	if v := c.view(); v.Left != 0 {
		t.Fatalf("at lunch: %+v", v)
	}
	*now = testLunch.Add(10 * time.Minute)
	if v := c.view(); v.Left != -600 || !v.Lunch.Equal(testLunch) {
		t.Fatalf("10 min after: %+v, want -600 and lunch where it was", v)
	}
	if got := c.left(); got != "-600.0" {
		t.Fatalf("X-Lunch-In after: %q", got)
	}
}

// TestLunchMoves: five minutes each way, back to the set time, and no move past a month from
// the set time. The reach is from the set time, not from now, so a clock set long ago, or far
// ahead, still moves.
func TestLunchMoves(t *testing.T) {
	c, now := clockAt()
	c.move(lunchStep)
	c.move(lunchStep)
	c.move(-lunchStep)
	if v := c.view(); !v.Lunch.Equal(testLunch.Add(5 * time.Minute)) {
		t.Fatalf("+5 +5 -5: %s", v.Lunch)
	}
	c.reset()
	if v := c.view(); !v.Lunch.Equal(testLunch) {
		t.Fatalf("reset: %s", v.Lunch)
	}
	c.at = testLunch.Add(lunchReach)
	if err := c.move(lunchStep); err == nil || !c.at.Equal(testLunch.Add(lunchReach)) {
		t.Fatalf("a move past a month: %v, lunch %s", err, c.at)
	}
	c.reset()
	for _, later := range []time.Duration{0, 365 * 24 * time.Hour, -365 * 24 * time.Hour} {
		*now = testLunch.Add(later)
		if err := c.move(lunchStep); err != nil {
			t.Errorf("now %s from the set time: %v", later, err)
		}
		c.reset()
	}
}

// TestLunchSurvivesARestart: the snapshot carries a moved lunch with its set time; a snapshot
// from another set time, one without it (such as the session clock's ends_at and left_s), or
// none at all gives the set time.
func TestLunchSurvivesARestart(t *testing.T) {
	c, _ := clockAt()
	c.move(-lunchStep)
	b, _ := json.Marshal(Snapshot{Clock: c.saved()})
	var s Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	d, _ := clockAt()
	d.restore(s.Clock)
	if v := d.view(); !v.Lunch.Equal(testLunch.Add(-5 * time.Minute)) {
		t.Fatalf("restored: %s, want five minutes before the set time", v.Lunch)
	}
	other := newLunchClock(testLunch.Add(24 * time.Hour))
	other.restore(s.Clock)
	if v := other.view(); !v.Lunch.Equal(testLunch.Add(24 * time.Hour)) {
		t.Fatalf("restored under another setting: %s, want that setting", v.Lunch)
	}
	var old Snapshot
	if err := json.Unmarshal([]byte(`{"clock":{"ends_at":"2030-01-03T10:45:00Z","left_s":2700,"lunch":"2030-01-05T11:50:00Z"}}`), &old); err != nil {
		t.Fatal(err)
	}
	e, _ := clockAt()
	e.restore(old.Clock)
	e.restore(nil)
	if v := e.view(); !v.Lunch.Equal(testLunch) {
		t.Fatalf("from a snapshot without the set time: %s, want the set time", v.Lunch)
	}
}

// TestOnlyTheHostMovesLunch: every page reads GET /clock; earlier, later and reset need the host
// key in X-Host-Key. A wrong key, no key, or a referee with no host key moves nothing.
func TestOnlyTheHostMovesLunch(t *testing.T) {
	serve := func(c *lunchClock, key string) *http.ServeMux {
		mux := http.NewServeMux()
		addClock(mux, c, key)
		return mux
	}
	do := func(mux *http.ServeMux, method, path, key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		if key != "" {
			r.Header.Set("X-Host-Key", key)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	c, _ := clockAt()
	c.move(lunchStep)
	mux := serve(c, "belgrade-host")
	for _, key := range []string{"", "wrong", "belgrade-hos", "belgrade-host-"} {
		for _, move := range []string{"earlier", "later", "reset"} {
			if w := do(mux, "POST", "/clock/"+move, key); w.Code != 403 {
				t.Errorf("POST /clock/%s with key %q: %d, want 403", move, key, w.Code)
			}
		}
	}
	if !c.at.Equal(testLunch.Add(lunchStep)) {
		t.Fatalf("a refused move moved lunch to %s", c.at)
	}
	if w := do(mux, "POST", "/clock/later", "belgrade-host"); w.Code != 200 || !strings.Contains(w.Body.String(), `"lunch":"2030-01-05T11:55:00Z"`) {
		t.Fatalf("later with the host key: %d %s", w.Code, w.Body)
	}
	if w := do(mux, "POST", "/clock/earlier", "belgrade-host"); w.Code != 200 || !c.at.Equal(testLunch.Add(lunchStep)) {
		t.Fatalf("earlier with the host key: %d %s", w.Code, w.Body)
	}
	if w := do(mux, "POST", "/clock/reset", "belgrade-host"); w.Code != 200 || !c.at.Equal(testLunch) {
		t.Fatalf("reset with the host key: %d %s", w.Code, w.Body)
	}
	w := do(mux, "GET", "/clock", "")
	var v clockView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Left != (45*time.Hour+45*time.Minute).Seconds() {
		t.Fatalf("GET /clock: %d %s", w.Code, w.Body)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("GET /clock Cache-Control %q, want no-store", cc)
	}
	for _, gone := range []string{"start"} {
		if w := do(mux, "POST", "/clock/"+gone, "belgrade-host"); w.Code != 404 && w.Code != 405 {
			t.Errorf("POST /clock/%s: %d, want it gone", gone, w.Code)
		}
	}
	// No host key on the referee: nobody, not even an empty header, moves it.
	d, _ := clockAt()
	open := serve(d, "")
	if w := do(open, "POST", "/clock/later", ""); w.Code != 403 || !d.at.Equal(testLunch) {
		t.Fatalf("later on a referee with no host key: %d, lunch %s", w.Code, d.at)
	}
}

// TestCardAndDashCarryLunch: the join page's card and the hosted dashboard read the clock from
// the X-Lunch-In header on reads they already make, so a phone gains no poll.
func TestCardAndDashCarryLunch(t *testing.T) {
	c, _ := clockAt()
	h := withLunch(c, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("{}")) })
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest("GET", "/card?name=x", nil))
	if got := w.Header().Get("X-Lunch-In"); got != "164700.0" {
		t.Fatalf("X-Lunch-In %q, want 164700.0 (45 h 45 min)", got)
	}
}

// TestEveryScreenShowsLunch: the big screen (intro and main), /watch, the join page and the
// hosted dashboard each hold a lunch label and load clock.js; the host's buttons are hidden
// until a host key; the script takes the key from the fragment only, and no Start is left.
func TestEveryScreenShowsLunch(t *testing.T) {
	site := webText(t)
	labels := map[string]int{"web/index.html": 2, "web/watch/index.html": 2, "web/join/index.html": 1, "web/join/dash.html": 1}
	for f, n := range labels {
		if got := strings.Count(site[f], "data-lunch"); got != n {
			t.Errorf("%s has %d lunch labels, want %d", f, got, n)
		}
		if !strings.Contains(site[f], `clock.js"></script>`) && !strings.Contains(site[f], `clock.js" data-once></script>`) {
			t.Errorf("%s does not load clock.js", f)
		}
	}
	for _, f := range []string{"web/index.html", "web/watch/index.html"} {
		for _, want := range []string{`id="session-clock"`, `id="clock-host"`, `data-move="earlier"`, `data-move="later"`, `data-move="reset"`} {
			if !strings.Contains(site[f], want) {
				t.Errorf("%s lacks %s", f, want)
			}
		}
		if strings.Contains(site[f], `data-move="start"`) {
			t.Errorf("%s still has the session clock's Start", f)
		}
		if !strings.Contains(site[f], `id="clock-host" class="host-bar" hidden>`) && !strings.Contains(site[f], `id="clock-host" hidden>`) {
			t.Errorf("%s shows the host's buttons before a host key", f)
		}
	}
	js := site["web/clock.js"]
	for _, want := range []string{"location.hash", "'X-Host-Key'", "history.replaceState", "fetch('/clock'", "to lunch'", "'Lunch!'"} {
		if !strings.Contains(js, want) {
			t.Errorf("web/clock.js lacks %s", want)
		}
	}
	if !strings.Contains(js, "location.hash.match(/(?:^#|&)host=") || strings.Contains(js, "get('host')") || strings.Contains(js, "?host=") {
		t.Error("web/clock.js reads the host key from the query, which reaches the referee's logs")
	}
}

// TestDeployTakesTheHostKey: HOST_KEY reaches the referee's env as RUSH_HOST_KEY and changes
// nothing else; the printed commands show <HOST_KEY> in its place, so the key is never on the
// terminal, not even in a dry run; without it the commands are the ones printed before; a key
// that would break the env list is refused, and the refusal does not print it.
func TestDeployTakesTheHostKey(t *testing.T) {
	dry := func(env ...string) (string, error) {
		out, err, _ := runScript(t, "deploy-referee.sh", append(env, projectEnv...), "--dry-run")
		return out, err
	}
	cmds := func(out string) string {
		var l []string
		for _, s := range strings.Split(out, "\n") {
			if strings.HasPrefix(s, "+ ") {
				l = append(l, s)
			}
		}
		return strings.Join(l, "\n")
	}
	off, err := dry()
	if err != nil || strings.Contains(off, "RUSH_HOST_KEY") || !strings.Contains(off, "clock:   to lunch at 12:30 (the default) on the day the referee starts, UTC; no host key") {
		t.Fatalf("without HOST_KEY: %v\n%s", err, off)
	}
	on, err := dry("HOST_KEY=a-host-key-for-tests")
	if err != nil || !strings.Contains(on, "clock:   to lunch at 12:30 (the default) on the day the referee starts, UTC; the host moves it from /watch#host=<HOST_KEY>") {
		t.Fatalf("HOST_KEY: %v\n%s", err, on)
	}
	if strings.Contains(on, "a-host-key-for-tests") {
		t.Errorf("the dry run prints the host key:\n%s", on)
	}
	if !strings.Contains(cmds(on), ",RUSH_HOST_KEY=<HOST_KEY>") || strings.Replace(cmds(on), ",RUSH_HOST_KEY=<HOST_KEY>", "", 1) != cmds(off) {
		t.Errorf("HOST_KEY changes more than RUSH_HOST_KEY:\n%s", on)
	}
	for _, bad := range []string{"short", "with,comma=x", "with space1", strings.Repeat("k", 65)} {
		out, err := dry("HOST_KEY=" + bad)
		if err == nil {
			t.Errorf("HOST_KEY=%s was taken:\n%s", bad, out)
		} else if strings.Contains(out, bad) {
			t.Errorf("the refusal of HOST_KEY prints it:\n%s", out)
		}
	}
}

// TestDeployTakesTheSessionDay: DAY, ZONE, STARTS and LUNCH reach the referee's env as
// RUSH_DAY, RUSH_ZONE, RUSH_STARTS and RUSH_LUNCH; without them none is passed, and a value
// the referee could not read is refused before any call.
func TestDeployTakesTheSessionDay(t *testing.T) {
	out, err, _ := runScript(t, "deploy-referee.sh", append([]string{"DAY=2030-01-05", "ZONE=Europe/Belgrade", "STARTS=11:00 14:00", "LUNCH=12:45"}, projectEnv...), "--dry-run")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{",RUSH_DAY=2030-01-05", ",RUSH_ZONE=Europe/Belgrade", ",RUSH_STARTS=11:00 14:00", ",RUSH_LUNCH=12:45",
		"starts:  11:00 14:00 on 2030-01-05, Europe/Belgrade", "clock:   to lunch at 12:45 on 2030-01-05, Europe/Belgrade;"} {
		if !strings.Contains(out, want) {
			t.Errorf("the dry run lacks %q:\n%s", want, out)
		}
	}
	// The edges that are on the calendar and the clock pass.
	for _, kv := range []string{"DAY=2028-02-29", "DAY=2000-02-29", "DAY=2027-12-31", "STARTS=00:00 23:59", "LUNCH=9:05", "LUNCH=23:59",
		"LUNCH=2028-02-29T23:59:59Z", "LUNCH=2027-03-06T12:45:00-05:30"} {
		if out, err, _ := runScript(t, "deploy-referee.sh", append([]string{kv}, projectEnv...), "--dry-run"); err != nil {
			t.Errorf("%s was refused: %v\n%s", kv, err, out)
		}
	}
	off, err, _ := runScript(t, "deploy-referee.sh", projectEnv, "--dry-run")
	if err != nil || strings.Contains(off, "RUSH_DAY") || strings.Contains(off, "RUSH_ZONE") || strings.Contains(off, "RUSH_STARTS") || strings.Contains(off, "RUSH_LUNCH") {
		t.Errorf("without the values: %v\n%s", err, off)
	}
	// Shapes the referee cannot read, and values in the right shape that are not on the calendar
	// or the clock: each stops the script before the build, not the referee after the push.
	for _, kv := range []string{"DAY=5 January", "ZONE=Europe Belgrade", "STARTS=11:00,14:00", "STARTS=noon", "LUNCH=half twelve", "LUNCH=12:45,x",
		"DAY=2027-13-45", "DAY=2027-02-29", "DAY=2027-04-31", "DAY=2027-00-10", "STARTS=25:00", "STARTS=11:00 24:00", "LUNCH=99:99", "LUNCH=24:00",
		"LUNCH=2027-02-30T12:45:00+01:00", "LUNCH=2027-03-06T25:00:00Z", "LUNCH=2027-03-06T12:45:00+01:99"} {
		out, err, calls := runScript(t, "deploy-referee.sh", append([]string{kv}, projectEnv...), "--dry-run")
		name := strings.SplitN(kv, "=", 2)[0]
		if err == nil || !strings.Contains(out, name+" is ") {
			t.Errorf("%s was not refused:\n%s", kv, out)
		}
		if calls != "" {
			t.Errorf("%s: called before the refusal:\n%s", kv, calls)
		}
	}
}

// TestScriptsNeedAProject: no script has a default project, so none aims at somebody else's;
// each stops with a clear word, before any call, when PROJECT is not set.
func TestScriptsNeedAProject(t *testing.T) {
	for _, c := range []struct {
		script string
		env    []string
	}{
		{"deploy-referee.sh", []string{"GAME=Test Rush", "JOIN_CODE=test-code"}},
		{"bootstrap.sh", []string{"BILLING=000000-000000-000000"}},
		{"set-maps-cap.sh", nil},
		{"publish-car.sh", nil},
	} {
		out, err, calls := runScript(t, c.script, append(c.env, "PROJECT="), "--dry-run")
		if err == nil || !strings.Contains(out, "PROJECT is required") {
			t.Errorf("%s without PROJECT: %v\n%s", c.script, err, out)
		}
		if calls != "" {
			t.Errorf("%s without PROJECT called:\n%s", c.script, calls)
		}
	}
}
