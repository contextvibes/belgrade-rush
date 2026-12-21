package main

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeMetadata stands in for the metadata server's identity endpoint. It hands
// out a JWT-shaped token per audience, expiring at exp, and counts the fetches.
type fakeMetadata struct {
	mu   sync.Mutex
	exp  time.Time
	hits map[string]int // by audience
	srv  *httptest.Server
}

func newFakeMetadata(t *testing.T, exp time.Time) *fakeMetadata {
	m := &fakeMetadata{exp: exp, hits: map[string]int{}}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/computeMetadata/v1/instance/service-accounts/default/identity" ||
			r.Header.Get("Metadata-Flavor") != "Google" {
			http.Error(w, "not the identity endpoint", 404)
			return
		}
		aud := r.URL.Query().Get("audience")
		m.mu.Lock()
		m.hits[aud]++
		n := m.hits[aud]
		m.mu.Unlock()
		fmt.Fprint(w, fakeJWT(aud, n, m.exp))
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *fakeMetadata) count(aud string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hits[aud]
}

func fakeJWT(aud string, n int, exp time.Time) string {
	enc := base64.RawURLEncoding.EncodeToString
	payload := fmt.Sprintf(`{"aud":%q,"exp":%d,"n":%d}`, aud, exp.Unix(), n)
	return enc([]byte(`{"alg":"RS256"}`)) + "." + enc([]byte(payload)) + ".sig"
}

// clientTo is a brain client that connects every host name to the test server
// named for it, so a taxi can sit at a real-looking .run.app URL in a test.
func clientTo(t *testing.T, hosts map[string]*httptest.Server) *http.Client {
	return &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // the test servers' own certificate
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, _ := net.SplitHostPort(addr)
			srv := hosts[host]
			if srv == nil {
				t.Errorf("dial to %s: no test server for it", addr)
				return nil, fmt.Errorf("no test server for %s", addr)
			}
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		},
	}}
}

const privateTaxi = "https://taxi-000000000000.europe-west4.run.app"

// TestPrivateTaxiAnswersTheReferee: a private Cloud Run taxi lets through only a
// call with the referee's ID token for its own URL. The referee's calls get
// through, one token serves every call, and a public taxi outside .run.app is
// still called, without any token.
func TestPrivateTaxiAnswersTheReferee(t *testing.T) {
	meta := newFakeMetadata(t, time.Now().Add(time.Hour))
	want := "Bearer " + fakeJWT(privateTaxi, 1, meta.exp)
	private := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != want { // what Cloud Run's invoker check stands for
			http.Error(w, "forbidden", 403)
			return
		}
		fmt.Fprint(w, `{"action":"wait"}`)
	}))
	defer private.Close()
	var publicAuth []string
	var pmu sync.Mutex
	public := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pmu.Lock()
		publicAuth = append(publicAuth, r.Header.Get("Authorization"))
		pmu.Unlock()
		fmt.Fprint(w, `{"action":"wait"}`)
	}))
	defer public.Close()

	g := NewGame(nil, "straight", 20, 2*time.Second)
	g.ids = newIDTokens(meta.srv.URL)
	g.ids.logf = t.Logf
	g.client = clientTo(t, map[string]*httptest.Server{
		"taxi-000000000000.europe-west4.run.app": private,
		"taxi.example.com":                       public,
	})
	pv := &Vehicle{ID: "v1", Name: "Private", URL: privateTaxi}
	ov := &Vehicle{ID: "v2", Name: "Public", URL: "https://taxi.example.com/b/1"}
	for i := 0; i < 3; i++ {
		g.ask(pv, pv.URL, []byte(`{}`))
		g.ask(ov, ov.URL, []byte(`{}`))
	}

	if pv.Asks != 3 || pv.Timeouts != 0 {
		t.Errorf("private taxi: %d asks, %d missed; want 3 asks, 0 missed", pv.Asks, pv.Timeouts)
	}
	if n := meta.count(privateTaxi); n != 1 {
		t.Errorf("ID token fetches for %s: %d; want 1 (cached)", privateTaxi, n)
	}
	if ov.Asks != 3 || ov.Timeouts != 0 {
		t.Errorf("public taxi: %d asks, %d missed; want 3 asks, 0 missed", ov.Asks, ov.Timeouts)
	}
	for _, a := range publicAuth {
		if a != "" {
			t.Errorf("public taxi off .run.app got Authorization %q; want none", a)
		}
	}
	t.Logf("private: %d asks, %d missed, %d token fetch; public: %d asks, %d missed, headers %q",
		pv.Asks, pv.Timeouts, meta.count(privateTaxi), ov.Asks, ov.Timeouts, publicAuth)
}

// TestIDTokenCachePerAudience: one token per taxi URL, reused until shortly
// before its exp claim, then fetched again; the counter says how many.
func TestIDTokenCachePerAudience(t *testing.T) {
	t0 := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	now := t0
	meta := newFakeMetadata(t, t0.Add(time.Hour))
	ids := newIDTokens(meta.srv.URL)
	ids.now = func() time.Time { return now }
	var lines []string
	ids.logf = func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) }
	ctx := context.Background()
	a, b := privateTaxi+"/move", "https://other-000000000000.europe-west1.run.app"

	for i := 0; i < 5; i++ {
		ids.forURL(ctx, a)
		ids.forURL(ctx, b)
	}
	if meta.count(privateTaxi) != 1 || meta.count(b) != 1 {
		t.Fatalf("after 5 calls each: fetches %d and %d; want 1 and 1", meta.count(privateTaxi), meta.count(b))
	}
	now = t0.Add(time.Hour - idTokenEarly - time.Second) // still before the refresh point
	ids.forURL(ctx, a)
	if n := meta.count(privateTaxi); n != 1 {
		t.Fatalf("just before the refresh point: %d fetches; want 1", n)
	}
	meta.mu.Lock()
	meta.exp = t0.Add(2 * time.Hour)
	meta.mu.Unlock()
	now = t0.Add(time.Hour - idTokenEarly) // the refresh point
	if tok := ids.forURL(ctx, a); tok != fakeJWT(privateTaxi, 2, t0.Add(2*time.Hour)) {
		t.Fatalf("at the refresh point: token %q; want the second one", tok)
	}
	if r := ids.takeReport(time.Hour); r != "idtoken: last 1h0m0s, 3 fetches for 2 taxi URLs, at most 2 for one" {
		t.Errorf("report %q", r)
	}
	if r := ids.takeReport(time.Hour); !strings.Contains(r, "0 fetches for 0 taxi URLs") {
		t.Errorf("report after reset %q; want zero", r)
	}
	for _, l := range lines {
		t.Log(l)
	}
	if len(lines) != 3 || !strings.Contains(lines[2], "fetch 2 for it") {
		t.Errorf("log %q; want three fetch lines, the last for its second fetch", lines)
	}
}

// TestNoMetadataServer: on a laptop there is no metadata server. The call goes
// out without a token, and the log says so once, however many calls follow.
func TestNoMetadataServer(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	base := gone.URL
	gone.Close() // nothing listens there now
	now := time.Now()
	ids := newIDTokens(base)
	ids.now = func() time.Time { return now }
	var lines []string
	ids.logf = func(f string, a ...any) { lines = append(lines, fmt.Sprintf(f, a...)) }
	for i := 0; i < 5; i++ {
		if tok := ids.forURL(context.Background(), privateTaxi); tok != "" {
			t.Fatalf("token %q with no metadata server", tok)
		}
		now = now.Add(idTokenRetry) // each call past the retry wait, so each one tries
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "called without one") {
		t.Fatalf("log %q; want exactly one line saying brains are called without a token", lines)
	}
	t.Log(lines[0])
}

// TestAudience: only an https .run.app URL gets a token, and its audience is
// the service's own URL, with no path.
func TestAudience(t *testing.T) {
	for in, want := range map[string]string{
		privateTaxi:                           privateTaxi,
		privateTaxi + "/":                     privateTaxi,
		privateTaxi + "/move?x=1":             privateTaxi,
		"https://TAXI-1.europe-west4.Run.App": "https://taxi-1.europe-west4.run.app",
		"http://taxi-1.europe-west4.run.app":  "", // never over plain http
		"https://taxi-1.run.app:8443":         "",
		"https://u:p@taxi-1.run.app":          "",
		"https://taxi.example.com":            "", // the open class
		"https://run.app.example.com":         "",
		"https://.run.app":                    "",
		"http://localhost:9090/b/0":           "", // -local-brains
		"":                                    "",
	} {
		if got := audience(in); got != want {
			t.Errorf("audience(%q) = %q; want %q", in, got, want)
		}
	}
}

// A hosted taxi is asked through the same path: with -hosted-url on .run.app, every
// call carries the ID token for the service's own URL, and the taxis share the one cached token
// (the hosted service is private, the referee its only invoker).
func TestHostedServiceGetsTheIDToken(t *testing.T) {
	const hostedURL = "https://hosted-000000000000.europe-west4.run.app"
	meta := newFakeMetadata(t, time.Now().Add(time.Hour))
	want := "Bearer " + fakeJWT(hostedURL, 1, meta.exp)
	var mu sync.Mutex
	asked := map[string]int{}
	hs := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != want {
			http.Error(w, "forbidden", 403)
			return
		}
		mu.Lock()
		asked[r.URL.Path]++
		mu.Unlock()
		fmt.Fprint(w, `{"action":"wait"}`)
	}))
	defer hs.Close()

	g := NewGame(nil, "straight", 20, 2*time.Second)
	g.ids = newIDTokens(meta.srv.URL)
	g.ids.logf = t.Logf
	g.client = clientTo(t, map[string]*httptest.Server{"hosted-000000000000.europe-west4.run.app": hs})
	g.hostedURL = hostedURL
	for _, id := range []string{"v1", "v2"} {
		v := &Vehicle{ID: id, Name: id, Class: classHosted}
		g.ask(v, g.hostedURL+"/t/"+v.ID, []byte(`{}`))
		if v.Asks != 1 || v.Timeouts != 0 {
			t.Errorf("%s: %d asks, %d missed; want 1 ask, 0 missed", id, v.Asks, v.Timeouts)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if asked["/t/v1/move"] != 1 || asked["/t/v2/move"] != 1 {
		t.Errorf("calls that carried the token: %v; want one each on /t/v1/move and /t/v2/move", asked)
	}
	if n := meta.count(hostedURL); n != 1 {
		t.Errorf("ID token fetches for %s: %d; want 1 (cached)", hostedURL, n)
	}
}
