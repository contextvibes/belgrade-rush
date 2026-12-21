package main

import (
	"context"
	"fmt"
	mrand "math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	taxiName = "projects/000000000000/locations/europe-west4/services/taxi"
	taxiURL  = "https://taxi-000000000000.europe-west4.run.app"
	refSA    = "serviceAccount:referee@my-project.iam.gserviceaccount.com"
)

// A Service and a Policy as the v2 API answers them, trimmed to the fields read.
var (
	taxiServiceJSON = `{"name":"projects/attendee-proj/locations/europe-west4/services/taxi",
 "uri":"https://taxi-abcd1234ef-ez.a.run.app",
 "urls":["https://taxi-000000000000.europe-west4.run.app","https://taxi-abcd1234ef-ez.a.run.app"],
 "ingress":"INGRESS_TRAFFIC_ALL",
 "scaling":{"minInstanceCount":0,"maxInstanceCount":3,"scalingMode":"AUTOMATIC"},
 "template":{"containers":[{"image":"europe-docker.pkg.dev/x/y/car:1","resources":{"limits":{"cpu":"1","memory":"512Mi"},"cpuIdle":true}}]}}`
	taxiPolicyJSON = `{"version":1,"etag":"BwY=","bindings":[
 {"role":"roles/run.invoker","members":["` + refSA + `"]},
 {"role":"roles/run.viewer","members":["` + refSA + `"]}]}`
	deniedJSON = `{"error":{"code":403,"message":"Permission 'run.services.get' denied on resource 'projects/000000000000/locations/europe-west4/services/taxi' (or resource may not exist).","status":"PERMISSION_DENIED"}}`
)

// fakeRunAPI stands in for run.googleapis.com. granted says whether the
// referee holds run.viewer; calls counts requests.
type fakeRunAPI struct {
	mu      sync.Mutex
	granted bool
	calls   int
	auth    []string
	srv     *httptest.Server
}

func newFakeRunAPI(t *testing.T, granted bool) *fakeRunAPI {
	f := &fakeRunAPI{granted: granted}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.calls++
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		granted := f.granted
		f.mu.Unlock()
		if !granted {
			w.WriteHeader(403)
			fmt.Fprint(w, deniedJSON)
			return
		}
		switch {
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, ":getIamPolicy"):
			fmt.Fprint(w, taxiPolicyJSON)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/v2/projects/"):
			fmt.Fprint(w, taxiServiceJSON)
		default:
			http.Error(w, "not found", 404)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeRunAPI) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func testReader(api *fakeRunAPI, every time.Duration, now *time.Time, lines *[]string) *runReader {
	r := newRunReader(every)
	r.api = api.srv.URL
	r.token = func(context.Context) (string, error) { return "ya29.referee", nil }
	r.now = func() time.Time { return *now }
	r.rng = mrand.New(mrand.NewSource(1))
	r.logf = func(f string, a ...any) { *lines = append(*lines, fmt.Sprintf(f, a...)) }
	return r
}

func TestRunServiceName(t *testing.T) {
	for in, want := range map[string]string{
		taxiURL:           taxiName,
		taxiURL + "/move": taxiName,
		"https://blue---taxi-000000000000.europe-west4.run.app": taxiName, // a traffic tag
		"https://my-fast-taxi-12.europe-west1.run.app":          "projects/12/locations/europe-west1/services/my-fast-taxi",
		"https://taxi-abcd1234ef-ez.a.run.app":                  "", // the other form: not parsed
		"https://taxi-abc.europe-west4.run.app":                 "", // no project number
		"https://000000000000.europe-west4.run.app":             "", // no service name
		"https://taxi-.europe-west4.run.app":                    "",
		"http://taxi-000000000000.europe-west4.run.app":         "",
		"https://taxi.example.com":                              "", // the open class
		"":                                                      "",
	} {
		if got, _ := runServiceName(in); got != want {
			t.Errorf("runServiceName(%q) = %q; want %q", in, got, want)
		}
	}
}

// TestRunReadReturnsTheSettings: with run.viewer granted, one read returns the
// fields 9.3 and pricing need, and the log line carries them.
func TestRunReadReturnsTheSettings(t *testing.T) {
	api := newFakeRunAPI(t, true)
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	var lines []string
	r := testReader(api, 3*time.Minute, &now, &lines)
	r.track("v1", taxiURL, false)
	for _, j := range r.due() {
		r.do(context.Background(), j)
	}
	rr := r.latest("v1")
	if !rr.OK() {
		t.Fatalf("read failed: %+v", rr)
	}
	s := rr.Service
	if s.InvokerIamDisabled || len(s.URLs) != 2 || s.URLs[0] != taxiURL ||
		s.Scaling.MaxInstanceCount != 3 || s.Template.Containers[0].Resources.Limits["cpu"] != "1" ||
		s.Template.Containers[0].Resources.Limits["memory"] != "512Mi" {
		t.Errorf("service read: %+v", s)
	}
	if len(rr.Policy.Bindings) != 2 || rr.Policy.Bindings[0].Role != "roles/run.invoker" || rr.Policy.Bindings[0].Members[0] != refSA {
		t.Errorf("policy read: %+v", rr.Policy)
	}
	if api.count() != 2 || api.auth[0] != "Bearer ya29.referee" {
		t.Errorf("API calls %d with %q; want 2 with the referee's access token", api.count(), api.auth)
	}
	want := "invokerIamDisabled=false urls=[" + taxiURL + " https://taxi-abcd1234ef-ez.a.run.app] scaling=AUTOMATIC/min 0/max 3/manual 0 limits=[cpu=1 memory=512Mi] bindings=[roles/run.invoker=" + refSA + " roles/run.viewer=" + refSA + "]"
	if len(lines) != 1 || !strings.HasSuffix(lines[0], want) {
		t.Fatalf("log %q; want one line ending %q", lines, want)
	}
	t.Log(lines[0])
}

// TestRunReadRefusedIsLogged: without the grant the read is refused, logged
// once (not again while nothing changes), counted, and the taxi stays on the
// schedule; once granted, the next read succeeds and is logged.
func TestRunReadRefusedIsLogged(t *testing.T) {
	api := newFakeRunAPI(t, false)
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	var lines []string
	r := testReader(api, 3*time.Minute, &now, &lines)
	r.track("v1", taxiURL, false)
	for i := 0; i < 2; i++ {
		for _, j := range r.due() {
			r.do(context.Background(), j)
		}
		now = now.Add(3 * time.Minute)
	}
	rr := r.latest("v1")
	if rr.OK() || !rr.Refused || !strings.Contains(rr.Err, "HTTP 403: PERMISSION_DENIED") {
		t.Fatalf("read %+v; want refused with the API's 403", rr)
	}
	if api.count() != 2 {
		t.Errorf("API calls %d; want 2 (one refused get per read, no getIamPolicy after it)", api.count())
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "keeps driving") {
		t.Fatalf("log %q; want one refusal line", lines)
	}
	t.Log(lines[0])
	if rep := r.takeReport(time.Minute); rep != "runread: last 1m0s, 2 API calls for 1 taxis, 2 reads refused" {
		t.Errorf("report %q", rep)
	}
	api.mu.Lock()
	api.granted = true
	api.mu.Unlock()
	for _, j := range r.due() {
		r.do(context.Background(), j)
	}
	if !r.latest("v1").OK() || len(lines) != 2 || !strings.Contains(lines[1], " read: invokerIamDisabled=false") {
		t.Fatalf("after the grant: log %q", lines)
	}
}

// TestRunReadSchedule, through the game: a registration is read at once, then
// not again for one interval; a re-point is read at once; a re-point off
// .run.app leaves the schedule, and a hosted taxi is never on it.
func TestRunReadSchedule(t *testing.T) {
	api := newFakeRunAPI(t, true)
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	var lines []string
	g := NewGame(nil, "straight", 20, time.Second)
	g.runs = testReader(api, 3*time.Minute, &now, &lines)
	v, err := g.Register("Taxi", taxiURL, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Register("Hosted", "", ""); err != nil {
		t.Fatal(err)
	}
	ids := func() (out []string) {
		for _, j := range g.runs.due() {
			out = append(out, j.id)
			g.runs.do(context.Background(), j)
		}
		return out
	}
	if got := ids(); len(got) != 1 || got[0] != v.ID {
		t.Fatalf("at registration: due %v; want [%s]", got, v.ID)
	}
	now = now.Add(3*time.Minute - time.Second)
	if got := ids(); len(got) != 0 {
		t.Fatalf("a second before the interval: due %v; want none", got)
	}
	if _, err := g.Register("Taxi", "https://taxi2-000000000000.europe-west4.run.app", v.Token); err != nil {
		t.Fatal(err)
	}
	if got := ids(); len(got) != 1 {
		t.Fatalf("after a re-point: due %v; want the taxi at once", got)
	}
	if r := g.runs.latest(v.ID); r == nil || r.URL != "https://taxi2-000000000000.europe-west4.run.app" {
		t.Fatalf("latest read is for %v; want the new URL", r)
	}
	now = now.Add(3 * time.Minute)
	if got := ids(); len(got) != 1 {
		t.Fatalf("one interval after the re-point: due %v; want the taxi", got)
	}
	if _, err := g.Register("Taxi", "https://taxi.example.com", v.Token); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if got := ids(); len(got) != 0 || g.runs.latest(v.ID) != nil {
		t.Fatalf("re-pointed off .run.app: due %v; want none and no read kept", got)
	}
}

// TestReadsAMinuteAt100Taxis: 100 Cloud Run taxis restored after a restart,
// read every 3 minutes for 15 minutes, one tick a second. The busiest minute
// stays far under the quota of 3,000 read requests a minute, and the restart's
// first reads are spread over the interval, not all in the first minute.
func TestReadsAMinuteAt100Taxis(t *testing.T) {
	api := newFakeRunAPI(t, true)
	t0 := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	now := t0
	var lines []string
	g := NewGame(nil, "straight", 20, time.Second)
	g.runs = testReader(api, defaultReadEvery, &now, &lines)
	var snap Snapshot
	for i := 0; i < 100; i++ {
		snap.Vehicles = append(snap.Vehicles, SnapVehicle{ID: fmt.Sprintf("v%d", i+1), Name: fmt.Sprintf("T%d", i+1),
			URL: fmt.Sprintf("https://taxi%d-000000000000.europe-west4.run.app", i+1), Token: "t", At: landmarks[0].ID})
	}
	g.Restore(snap)
	perMinute := make([]int, 15)
	for s := 0; s < 15*60; s++ {
		now = t0.Add(time.Duration(s) * time.Second)
		before := api.count()
		for _, j := range g.runs.due() {
			g.runs.do(context.Background(), j)
		}
		perMinute[s/60] += api.count() - before
	}
	most := 0
	for _, n := range perMinute {
		most = max(most, n)
	}
	t.Logf("API calls a minute, 100 taxis, every %s, after a restart: %v (quota 3000)", defaultReadEvery, perMinute)
	if most > 3000 {
		t.Errorf("busiest minute %d calls; the quota is 3000", most)
	}
	if perMinute[0] >= 200 {
		t.Errorf("first minute after the restart %d calls; want the 200 first reads spread over the interval", perMinute[0])
	}
	if total := api.count(); total < 900 || total > 1100 {
		t.Errorf("%d calls in 15 minutes; want about 1000 (100 taxis × 2 calls × 5 intervals)", total)
	}
}

// TestAccessTokenShared: the helper moved out of the Firestore store hands out
// the metadata server's access token, fetched once while it is valid, and the
// user's token from GOOGLE_OAUTH_ACCESS_TOKEN when that is set.
func TestAccessTokenShared(t *testing.T) {
	var mu sync.Mutex
	fetches := 0
	meta := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/computeMetadata/v1/instance/service-accounts/default/token" || r.Header.Get("Metadata-Flavor") != "Google" {
			http.Error(w, "no", 404)
			return
		}
		mu.Lock()
		fetches++
		mu.Unlock()
		fmt.Fprint(w, `{"access_token":"ya29.sa","expires_in":3599,"token_type":"Bearer"}`)
	}))
	defer meta.Close()
	t.Setenv("GOOGLE_OAUTH_ACCESS_TOKEN", "")
	a := &accessTokens{base: meta.URL, client: meta.Client()}
	for i := 0; i < 3; i++ {
		tok, user, err := a.get(context.Background())
		if err != nil || tok != "ya29.sa" || user {
			t.Fatalf("get: %q %v %v", tok, user, err)
		}
	}
	if fetches != 1 {
		t.Errorf("%d fetches for 3 gets; want 1", fetches)
	}
	t.Setenv("GOOGLE_OAUTH_ACCESS_TOKEN", "ya29.user")
	if tok, user, _ := a.get(context.Background()); tok != "ya29.user" || !user {
		t.Errorf("with GOOGLE_OAUTH_ACCESS_TOKEN: %q user=%v", tok, user)
	}
}
