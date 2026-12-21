package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeDNS pins what a name resolves to, so a test needs no network.
func fakeDNS(m map[string]string) lookupFunc {
	return func(_ context.Context, host string) ([]netip.Addr, error) {
		s, ok := m[host]
		if !ok {
			return nil, errors.New("no such host")
		}
		var out []netip.Addr
		for _, a := range strings.Split(s, ",") {
			out = append(out, netip.MustParseAddr(a))
		}
		return out, nil
	}
}

var testDNS = fakeDNS(map[string]string{
	"car.example.com":    "93.184.215.14",
	"taxi.example.com":   "10.1.2.3",                  // a name that resolves to a private address
	"mixed.example.com":  "93.184.215.14,192.168.1.5", // one private address among public ones
	"v6.example.com":     "2606:2800:21f:cb07:6820:80da:af6b:8b2c",
	"ula.example.com":    "fd00::1",
	"mapped.example.com": "::ffff:10.0.0.1",
})

// TestRegistrationGuard: the check at registration and re-point.
func TestRegistrationGuard(t *testing.T) {
	refused := []string{
		"http://car.example.com",           // not https
		"https://127.0.0.1",                // loopback
		"https://10.0.0.1",                 // private
		"https://169.254.169.254",          // link-local, the metadata server
		"https://metadata.google.internal", // .internal
		"https://taxi.example.com",         // resolves to a private address
		"https://[::1]:8443",
		"https://[fd00::1]",
		"https://[fe80::1]",
		"https://100.64.0.1",
		"https://0.0.0.0",
		"https://[::]",
		"https://0.1.2.3",
		"https://172.16.0.1",
		"https://192.168.0.1",
		"https://[::ffff:127.0.0.1]",
		"https://mixed.example.com",
		"https://ula.example.com",
		"https://mapped.example.com",
		"https://METADATA.GOOGLE.INTERNAL.",
		"https://nowhere.example.com", // does not resolve
		"https://user:pw@car.example.com",
		"ftp://car.example.com",
	}
	for _, u := range refused {
		err := checkBrainURL(context.Background(), u, testDNS)
		if err == nil {
			t.Errorf("REFUSED? no: %s was accepted", u)
			continue
		}
		t.Logf("refused  %-36s %v", u, err)
	}
	for _, u := range []string{"https://car.example.com", "https://car.example.com/brain/", "https://v6.example.com", "https://93.184.215.14:8443"} {
		if err := checkBrainURL(context.Background(), u, testDNS); err != nil {
			t.Errorf("ACCEPTED? no: %s refused: %v", u, err)
			continue
		}
		t.Logf("accepted %s", u)
	}
}

// tlsFor makes c trust the httptest server and verify it as example.com,
// a name its certificate carries.
func tlsFor(c *http.Client, srv *httptest.Server) {
	cfg := srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	cfg.ServerName = "example.com"
	c.Transport.(*http.Transport).TLSClientConfig = cfg
}

// TestCallTimeRebinding: a name that was public at registration and resolves
// to a private address at call time is refused by the dialer. "localhost" is
// pinned public for the registration check; at call time the system resolver
// answers with loopback, which is where the test brain listens.
func TestCallTimeRebinding(t *testing.T) {
	var conns, moves atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		moves.Add(1)
		w.Write([]byte(`{"action":"wait"}`))
	}))
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	srv.StartTLS()
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	u := "https://localhost:" + strconv.Itoa(port)

	if err := checkBrainURL(context.Background(), u, fakeDNS(map[string]string{"localhost": "93.184.215.14"})); err != nil {
		t.Fatalf("registration: want accepted (the name was public then), got %v", err)
	}
	t.Logf("registration accepted %s (localhost pinned to 93.184.215.14)", u)

	g := NewGame(nil, "test", 20, 2*time.Second)
	tlsFor(g.client, srv)

	req, _ := http.NewRequest("POST", u+"/move", strings.NewReader("{}"))
	_, err := g.client.Do(req)
	if !errors.Is(err, errRefusedDial) {
		t.Errorf("call time: want the dialer's refusal, got %v", err)
	}
	t.Logf("call time: %v", err)

	v := &Vehicle{pending: true}
	g.ask(v, u, []byte("{}"))
	if conns.Load() != 0 || moves.Load() != 0 || v.Timeouts != 1 {
		t.Errorf("call time: the referee connected %d times, %d moves answered, timeouts %d; want 0, 0, 1",
			conns.Load(), moves.Load(), v.Timeouts)
	}
	t.Logf("call time: connections %d, moves %d, timeouts %d", conns.Load(), moves.Load(), v.Timeouts)
}

// TestRedirectNotFollowed: a brain that answers 302 to a private address is not
// followed; the turn counts as missed and the private address is never dialled.
func TestRedirectNotFollowed(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://10.0.0.1/move", http.StatusFound)
	}))
	defer srv.Close()

	var mu sync.Mutex
	var dialled []string
	g := NewGame(nil, "test", 20, 2*time.Second)
	// This test's brain is on loopback, so loopback is let through here; every
	// other address goes through the guard's own rule.
	g.client = brainClient(func(a netip.Addr) bool {
		mu.Lock()
		dialled = append(dialled, a.String())
		mu.Unlock()
		return !a.IsLoopback() && refusedAddr(a)
	})
	g.client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{
		RootCAs: srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs}

	req, _ := http.NewRequest("POST", srv.URL+"/move", strings.NewReader("{}"))
	resp, err := g.client.Do(req)
	if err != nil {
		t.Fatalf("want the 302 back as the response, got %v", err)
	}
	resp.Body.Close()
	t.Logf("response %d, Location %s", resp.StatusCode, resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusFound {
		t.Errorf("want 302 returned, not followed; got %d", resp.StatusCode)
	}

	v := &Vehicle{pending: true}
	g.ask(v, srv.URL, []byte("{}"))
	mu.Lock()
	defer mu.Unlock()
	for _, a := range dialled {
		if a != "127.0.0.1" {
			t.Errorf("dialled %s: the redirect was followed", a)
		}
	}
	if v.Timeouts != 1 {
		t.Errorf("want the turn counted missed, timeouts %d", v.Timeouts)
	}
	t.Logf("dialled %v, timeouts %d", dialled, v.Timeouts)
}

// TestRegisterSeam: the seam with registration. POST /register runs badURL, then
// guardRegisterURL. An empty URL passes both and joins as a hosted taxi; a
// non-empty URL that is not public is still refused, at registration and at
// re-point (the same call, with a token).
func TestRegisterSeam(t *testing.T) {
	ctx := context.Background()
	if badURL("", "") || guardRegisterURL(ctx, "", testDNS) != nil {
		t.Fatalf("empty URL: badURL %v, guard %v; want both to let it through",
			badURL("", ""), guardRegisterURL(ctx, "", testDNS))
	}
	g := NewGame(nil, "test", 1, time.Second)
	v, err := g.Register("phone", "", "")
	if err != nil || v.Class != classHosted {
		t.Fatalf("empty URL: class %q, err %v; want %q", v.Class, err, classHosted)
	}
	t.Logf("accepted (empty URL) class %q, token %d chars", v.Class, len(v.Token))

	for _, u := range []string{"http://car.example.com", "https://10.0.0.1", "https://169.254.169.254", "https://taxi.example.com"} {
		if badURL(u, "") {
			t.Fatalf("%s: badURL refused it first; this test is for the guard", u)
		}
		err := guardRegisterURL(ctx, u, testDNS)
		if err == nil {
			t.Errorf("REFUSED? no: %s was accepted", u)
			continue
		}
		t.Logf("refused  %-28s %v (registration and re-point of %q)", u, err, v.Name)
	}
	if err := guardRegisterURL(ctx, "https://car.example.com", testDNS); err != nil {
		t.Errorf("public URL refused: %v", err)
	}
}
