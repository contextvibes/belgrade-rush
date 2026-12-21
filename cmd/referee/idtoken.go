package main

// The referee's identity on a call to a Cloud Run taxi.
// A private taxi lets through only callers granted roles/run.invoker, and the
// caller proves who it is with a Google-signed ID token whose audience is the
// receiving service's URL (docs/secure-taxi-design.md § 2.1). On Cloud Run the
// token comes from the metadata server's identity endpoint. One token per taxi
// URL, kept until shortly before it expires (about an hour after creation), so a
// taxi costs about one fetch an hour. A taxi that is not on .run.app (the open
// class, a local preview) gets no token: its audience could not be checked by
// Google, and the token would travel to someone else's server for nothing.
//
// With no metadata server (a laptop run) the referee calls without a token and
// says so once in the log.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	// idTokenEarly: a cached token is replaced this long before its exp claim, so
	// a call never carries one that expires in flight.
	idTokenEarly = 5 * time.Minute
	// idTokenLife: the lifetime assumed when a token's exp claim cannot be read;
	// the documentation says "approximately an hour after creation".
	idTokenLife = time.Hour
	// idTokenRetry: after the metadata server failed, how long until it is asked again.
	idTokenRetry = time.Minute
)

type idToken struct {
	tok    string
	exp    time.Time // from the token's exp claim
	reuse  time.Time // exp less idTokenEarly: fetch again from here
	nFetch int       // fetches for this audience since the start
}

// idTokens is the one cache of ID tokens, under its own lock: ask runs in a
// goroutine per taxi, and the game's lock is not held there.
type idTokens struct {
	base   string // metadata server, e.g. http://metadata.google.internal
	client *http.Client
	now    func() time.Time
	logf   func(format string, args ...any)

	mu        sync.Mutex
	cache     map[string]*idToken // by audience
	downUntil time.Time           // metadata server failed; no fetch before this
	warned    bool                // the one "no metadata server" line is written
	hour      map[string]int      // fetches per audience since the last report
}

// metadataBase is the metadata server's address. GCE_METADATA_HOST is the
// variable Google's own client libraries read for the same thing; a local run
// can point it at a stand-in.
func metadataBase() string {
	if h := os.Getenv("GCE_METADATA_HOST"); h != "" {
		return "http://" + h
	}
	return "http://metadata.google.internal"
}

func newIDTokens(base string) *idTokens {
	return &idTokens{
		base: base,
		// Not the brain client: that one refuses link-local addresses, and the
		// metadata server is one (urlguard.go).
		client: &http.Client{Timeout: 2 * time.Second},
		now:    time.Now,
		logf:   log.Printf,
		cache:  map[string]*idToken{},
		hour:   map[string]int{},
	}
}

// audience is the token's audience for a brain URL: the service's own
// https://<host>, for a host on .run.app, and "" for any other URL, which is
// called without a token. "Custom domains are not supported for the aud value."
func audience(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return ""
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if !strings.HasSuffix(host, ".run.app") || host == ".run.app" {
		return ""
	}
	return "https://" + host
}

// forURL returns the bearer token to send with a call to raw, or "" to call
// without one: the URL is not on .run.app, or no token could be had in time.
func (t *idTokens) forURL(ctx context.Context, raw string) string {
	aud := audience(raw)
	if aud == "" {
		return ""
	}
	now := t.now()
	t.mu.Lock()
	if c := t.cache[aud]; c != nil && now.Before(c.reuse) {
		t.mu.Unlock()
		return c.tok
	}
	if now.Before(t.downUntil) {
		t.mu.Unlock()
		return ""
	}
	t.mu.Unlock()

	// Fetched without the lock, so one slow fetch holds up no other taxi. Two
	// taxis on one URL may both fetch once; each fetch is counted.
	tok, exp, err := t.fetch(ctx, aud)

	t.mu.Lock()
	defer t.mu.Unlock()
	if err != nil {
		if ctx.Err() != nil {
			return "" // the call's own deadline ran out; the server is not down
		}
		t.downUntil = t.now().Add(idTokenRetry)
		if !t.warned {
			t.warned = true
			t.logf("idtoken: no ID token from the metadata server (%v); brains on .run.app are called without one", err)
		}
		return ""
	}
	c := t.cache[aud]
	if c == nil {
		c = &idToken{}
		t.cache[aud] = c
	}
	c.tok, c.exp, c.reuse = tok, exp, exp.Add(-idTokenEarly)
	c.nFetch++
	t.hour[aud]++
	t.logf("idtoken: fetched for %s, fetch %d for it, valid until %s", aud, c.nFetch, exp.UTC().Format(time.RFC3339))
	return tok
}

func (t *idTokens) fetch(ctx context.Context, aud string) (string, time.Time, error) {
	u := t.base + "/computeMetadata/v1/instance/service-accounts/default/identity?audience=" + url.QueryEscape(aud)
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set("Metadata-Flavor", "Google")
	resp, err := t.client.Do(req)
	if err != nil {
		return "", time.Time{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode != 200 {
		return "", time.Time{}, fmt.Errorf("metadata server: HTTP %d", resp.StatusCode)
	}
	tok := strings.TrimSpace(string(raw))
	if tok == "" {
		return "", time.Time{}, errors.New("metadata server: empty token")
	}
	exp, ok := jwtExp(tok)
	if !ok {
		exp = t.now().Add(idTokenLife)
	}
	return tok, exp, nil
}

// jwtExp reads the exp claim of a JWT without checking its signature: the
// referee only needs to know when to fetch again ("you can decode the token and
// check the exp time", the service-to-service page).
func jwtExp(tok string) (time.Time, bool) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return time.Time{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return time.Time{}, false
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(b, &claims) != nil || claims.Exp <= 0 {
		return time.Time{}, false
	}
	return time.Unix(claims.Exp, 0), true
}

// report writes the fetch counter once per interval: how many fetches in it,
// for how many taxi URLs, and the most for any one. A taxi on one URL should
// show about one an hour.
func (t *idTokens) report(every time.Duration) {
	for range time.Tick(every) {
		t.logf("%s", t.takeReport(every))
	}
}

func (t *idTokens) takeReport(every time.Duration) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	total, most := 0, 0
	for _, n := range t.hour {
		total += n
		most = max(most, n)
	}
	s := fmt.Sprintf("idtoken: last %s, %d fetches for %d taxi URLs, at most %d for one", every, total, len(t.hour), most)
	t.hour = map[string]int{}
	return s
}
