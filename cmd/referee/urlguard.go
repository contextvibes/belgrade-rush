package main

// The URL guard for brain URLs. Any public HTTPS endpoint may play (the open
// class), so the referee must never be talked into calling something on its own
// side: itself, the metadata server, a private range. Checked twice: when a URL
// is registered or re-pointed (checkBrainURL), and again on every call, against
// the address the dialer actually connects to (brainClient), so a name that
// resolves somewhere else later is still refused. Redirects are never followed.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

var (
	cgnat     = netip.MustParsePrefix("100.64.0.0/10") // carrier-grade NAT, RFC 6598
	thisNet   = netip.MustParsePrefix("0.0.0.0/8")     // "this network": 0.x.x.x reaches the host itself
	errScheme = errors.New("only https URLs are accepted")
)

// refusedAddr reports whether the referee must not connect to a.
func refusedAddr(a netip.Addr) bool {
	a = a.Unmap() // ::ffff:10.0.0.1 is 10.0.0.1
	return !a.IsValid() ||
		a.IsLoopback() || // 127.0.0.0/8, ::1
		a.IsPrivate() || // 10/8, 172.16/12, 192.168/16, fc00::/7 (unique-local IPv6)
		a.IsLinkLocalUnicast() || // 169.254/16 (the metadata server's range), fe80::/10
		a.IsLinkLocalMulticast() || a.IsInterfaceLocalMulticast() || a.IsMulticast() ||
		a.IsUnspecified() || // 0.0.0.0, ::
		cgnat.Contains(a) || thisNet.Contains(a)
}

// lookupFunc resolves a host name; a test swaps it to pin what a name resolves to.
type lookupFunc func(ctx context.Context, host string) ([]netip.Addr, error)

func systemLookup(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

// checkBrainURL is the registration and re-point check. It returns why a URL is
// refused, or nil.
func checkBrainURL(ctx context.Context, raw string, lookup lookupFunc) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("not a URL")
	}
	if u.Scheme != "https" {
		return errScheme
	}
	if u.User != nil {
		return fmt.Errorf("a URL with a user or password is refused")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return fmt.Errorf("the URL has no host")
	}
	if host == "internal" || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("host %s: names ending .internal are refused", host)
	}
	var addrs []netip.Addr
	if a, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{a}
	} else {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		addrs, err = lookup(ctx, host)
		if err != nil || len(addrs) == 0 {
			return fmt.Errorf("host %s does not resolve", host)
		}
	}
	for _, a := range addrs {
		if refusedAddr(a) {
			return fmt.Errorf("host %s: address %s is not public", host, a.Unmap())
		}
	}
	return nil
}

// guardRegisterURL is what POST /register runs. An empty URL is a hosted taxi
// : the referee never calls it, so there is nothing to guard. Every
// other URL goes through checkBrainURL.
func guardRegisterURL(ctx context.Context, raw string, lookup lookupFunc) error {
	if raw == "" {
		return nil
	}
	return checkBrainURL(ctx, raw, lookup)
}

// localBrains is -local-brains, for a preview on one machine: the simulated players of
// cmd/bots and the Playwright game test answer on http://localhost, which the guard
// refuses. Off by default, read from no environment variable, and never set by
// infra/deploy-referee.sh (TestLocalBrainsOffByDefault), so a deployed referee cannot
// turn it on by its env.
var localBrains = flag.Bool("local-brains", false,
	"a local preview only: also admit brains on this machine's loopback, http or https (localhost, 127.0.0.0/8, ::1); never on a deploy")

// loopbackBrain reports whether raw is a brain URL on this machine's loopback: http or
// https, no user, and the host the name localhost or a loopback address. It is the one
// URL -local-brains admits beyond the guard; every other URL still goes through it.
func loopbackBrain(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && a.Unmap().IsLoopback()
}

// registerGuard is the check POST /register runs: guardRegisterURL, and with
// -local-brains a loopback URL let through as well.
func registerGuard(local bool) func(context.Context, string, lookupFunc) error {
	if !local {
		return guardRegisterURL
	}
	return func(ctx context.Context, raw string, lookup lookupFunc) error {
		if loopbackBrain(raw) {
			return nil
		}
		return guardRegisterURL(ctx, raw, lookup)
	}
}

// dialRule is the address rule the brain client dials by: refusedAddr, and with
// -local-brains loopback admitted. A private, link-local or metadata address is still
// refused at call time.
func dialRule(local bool) func(netip.Addr) bool {
	if !local {
		return refusedAddr
	}
	return func(a netip.Addr) bool { return !a.Unmap().IsLoopback() && refusedAddr(a) }
}

// errRefusedDial is what the dialer returns for an address that is not public.
var errRefusedDial = errors.New("url guard: refused address")

// guardDial is the call-time check: it runs on the address the dialer is about
// to connect to, after name resolution, for every connection.
func guardDial(refused func(netip.Addr) bool) func(network, address string, _ syscall.RawConn) error {
	return func(network, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || refused(ap.Addr()) {
			return fmt.Errorf("%w %s", errRefusedDial, address)
		}
		return nil
	}
}

// brainClient is the client the referee calls brains with. Its dialer refuses
// an address that is not public, and a redirect comes back as the response
// (not a 200, so the turn counts as missed) instead of being followed.
func brainClient(refused func(netip.Addr) bool) *http.Client {
	d := &net.Dialer{Timeout: 5 * time.Second, Control: guardDial(refused)}
	return &http.Client{
		Transport: &http.Transport{
			DialContext:  d.DialContext,
			MaxIdleConns: 1000, MaxIdleConnsPerHost: 100, IdleConnTimeout: 90 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
