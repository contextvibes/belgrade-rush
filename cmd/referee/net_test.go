package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// meterAt is a meter on a hand-moved time, and the time's hand.
func meterAt() (*netMeter, *time.Time) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	m := &netMeter{now: func() time.Time { return now }}
	m.sample()
	return m, &now
}

// TestNetCountsWhatTheRefereeSends: every body byte a handler writes is counted, through the
// wrapper the referee listens with; "now" is the rate over the samples; the total runs from the
// referee's start (the lunch clock has no start to count from).
func TestNetCountsWhatTheRefereeSends(t *testing.T) {
	m, now := meterAt()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /big", func(w http.ResponseWriter, r *http.Request) { w.Write(make([]byte, 125000)) })
	addNet(mux, m)
	srv := httptest.NewServer(m.wrap(mux))
	defer srv.Close()
	get := func(p string) []byte {
		r, err := http.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return b
	}
	view := func() netView {
		var v netView
		if err := json.Unmarshal(get("/net"), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	get("/big")
	if v := view(); v.Bytes != 125000 || v.Since != "start" {
		t.Fatalf("one 125 kB answer, no clock: %+v", v)
	}
	// 2 more in the next second: 250 kB in 1 s is 2 Mbit/s, the /net answers aside.
	before := m.served.Load()
	get("/big")
	get("/big")
	*now = now.Add(time.Second)
	m.sample()
	sent := m.served.Load() - before
	if v := view(); v.Bps < 2000000 || v.Bps != (m.samples[1].bytes-m.samples[0].bytes)*8 {
		t.Fatalf("rate: %+v, want the %d B of the last second as bits", v, sent)
	}

	get("/big")
	if v := view(); v.Since != "start" || v.Bytes < 500000 {
		t.Fatalf("total: %+v, want the four /big answers since the referee started", v)
	}
}

// TestNetRateIsTheLastWindow: the rate is the mean of the last netWindow seconds; older bytes fall out.
func TestNetRateIsTheLastWindow(t *testing.T) {
	m, now := meterAt()
	m.served.Add(10_000_000) // a burst, then quiet
	for i := 0; i < netWindow; i++ {
		*now = now.Add(time.Second)
		m.sample()
	}
	if v := m.view(); v.Bps != 8_000_000 {
		t.Fatalf("10 MB over the window of %d s: %d bit/s, want 8000000", netWindow, v.Bps)
	}
	*now = now.Add(time.Second)
	m.sample()
	if v := m.view(); v.Bps != 0 || len(m.samples) != netWindow+1 {
		t.Fatalf("a window after the burst: %d bit/s over %d samples, want 0 over %d", v.Bps, len(m.samples), netWindow+1)
	}
}

// TestBigScreenShowsTheBandwidth: the big screen holds the figure beside the clock and loads
// net.js; the phone view does not, so a phone reads no more than before.
func TestBigScreenShowsTheBandwidth(t *testing.T) {
	site := webText(t)
	screen := site["web/index.html"]
	block := strings.Index(screen, `<div class="session"`)
	end := strings.Index(screen, `<div class="readout"`)
	net := strings.Index(screen, `<p class="net" id="net"`)
	if block < 0 || end < block || net < block || net > end || !strings.Contains(screen[block:end], `id="session-clock"`) {
		t.Errorf("web/index.html: the figure is not in the clock's block (block %d to %d, figure at %d)", block, end, net)
	}
	if !strings.Contains(screen, `<script src="net.js"></script>`) {
		t.Error("web/index.html does not load net.js")
	}
	for _, f := range []string{"web/watch/index.html", "web/join/index.html"} {
		if strings.Contains(site[f], "net.js") {
			t.Errorf("%s loads net.js: a phone would read /net", f)
		}
	}
	js := site["web/net.js"]
	for _, want := range []string{"fetch('/net'", "Mbit/s", "v.since === 'clock'"} {
		if !strings.Contains(js, want) {
			t.Errorf("web/net.js lacks %s", want)
		}
	}
}
