package main

import (
	"context"
	"strings"
	"testing"
)

// TestOwnCarPageStatesTheURLRules holds web/workshop/own-car.html to the URL guard (urlguard.go):
// the page says the open class is in the session, names the contract and the join code, and
// states each rule the guard enforces. It also runs every example the page gives as refused
// through checkBrainURL, so a rule the page names but the guard does not enforce fails here.
func TestOwnCarPageStatesTheURLRules(t *testing.T) {
	b, err := webFS.ReadFile("web/workshop/own-car.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)

	for _, want := range []string{
		"POST /move",                        // the contract
		"Any public HTTPS service may play", // the open class
		"The open class is in the session",
		"join code",
		"https",
		"Loopback",
		"Private",
		"Link-local",
		"169.254.169.254", // the metadata server
		"Unique-local IPv6",
		"Carrier-grade NAT",
		"Unspecified",
		".internal",
		"does not follow redirects",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("own-car.html does not say %q", want)
		}
	}
	for _, gone := range []string{"One taxi per service, for now"} {
		if strings.Contains(page, gone) {
			t.Errorf("own-car.html still says %q", gone)
		}
	}

	// Each example the page gives as refused is refused by the guard itself.
	for _, u := range []string{
		"http://taxi.example.com",
		"https://user:pw@taxi.example.com",
		"https://127.0.0.1",
		"https://[::1]",
		"https://10.0.0.1",
		"https://172.16.0.1",
		"https://192.168.0.1",
		"https://169.254.169.254",
		"https://[fe80::1]",
		"https://[fd00::1]",
		"https://100.64.0.1",
		"https://0.0.0.0",
		"https://[::]",
		"https://224.0.0.1",
		"https://[ff02::1]",
		"https://0.1.2.3",
		"https://metadata.google.internal",
	} {
		if err := checkBrainURL(context.Background(), u, testDNS); err == nil {
			t.Errorf("the page lists %s as refused, and the guard accepted it", u)
		}
	}
}
