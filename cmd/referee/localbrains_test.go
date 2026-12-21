package main

import (
	"context"
	"flag"
	"net/netip"
	"os"
	"strings"
	"testing"
)

// TestLocalBrainsOffByDefault: -local-brains is off unless the flag is given, nothing
// in the deploy script gives it, and off it changes nothing: a loopback brain is
// refused at registration and at the dialer, exactly as before the flag.
func TestLocalBrainsOffByDefault(t *testing.T) {
	f := flag.Lookup("local-brains")
	if f == nil {
		t.Fatal("no -local-brains flag")
	}
	if f.DefValue != "false" || *localBrains {
		t.Fatalf("-local-brains default %q, value %v; want off", f.DefValue, *localBrains)
	}
	deploy, err := os.ReadFile("../../infra/deploy-referee.sh")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(deploy), "local-brains") {
		t.Fatal("infra/deploy-referee.sh mentions local-brains; a deploy must never set it")
	}

	ctx := context.Background()
	off := registerGuard(*localBrains)
	for _, u := range []string{"http://localhost:9090/b/0", "http://127.0.0.1:9090", "https://[::1]:8443"} {
		if err := off(ctx, u, testDNS); err == nil {
			t.Errorf("flag off: %s accepted at registration; want refused", u)
		}
	}
	if !dialRule(*localBrains)(netip.MustParseAddr("127.0.0.1")) {
		t.Error("flag off: the dialer admits 127.0.0.1; want refused")
	}
	t.Logf("default %q; loopback refused at registration and at the dialer", f.DefValue)
}

// TestLocalBrainsAdmitsLoopbackOnly: with the flag on, loopback is let in and
// nothing else is: a private, link-local, .internal or public http URL is still refused.
func TestLocalBrainsAdmitsLoopbackOnly(t *testing.T) {
	ctx := context.Background()
	on := registerGuard(true)
	for _, u := range []string{"http://localhost:9090/b/0", "http://127.0.0.1:9090", "http://[::1]:9090", "https://localhost"} {
		if err := on(ctx, u, testDNS); err != nil {
			t.Errorf("flag on: %s refused: %v", u, err)
		}
	}
	for _, u := range []string{
		"http://10.0.0.1", "http://169.254.169.254", "https://169.254.169.254",
		"http://metadata.google.internal", "http://car.example.com", "https://taxi.example.com",
		"http://user:pw@localhost:9090", "ftp://localhost",
	} {
		if err := on(ctx, u, testDNS); err == nil {
			t.Errorf("flag on: %s accepted; want refused", u)
		}
	}
	rule := dialRule(true)
	for _, a := range []string{"127.0.0.1", "::1", "::ffff:127.0.0.1"} {
		if rule(netip.MustParseAddr(a)) {
			t.Errorf("flag on: dialer refuses %s; want admitted", a)
		}
	}
	for _, a := range []string{"10.0.0.1", "169.254.169.254", "192.168.1.1", "fd00::1", "0.0.0.0"} {
		if !rule(netip.MustParseAddr(a)) {
			t.Errorf("flag on: dialer admits %s; want refused", a)
		}
	}
}
