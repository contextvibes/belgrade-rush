package main

// The referee's outbound bandwidth on the big screen. A load check found the room's network
// the first limit, not the referee: 26.1 Mbit/s for 120 phones. So the big screen shows what the referee is sending, small,
// beside the lunch clock: Mbit/s now, and the total since the referee started.
//
// It is measured here, from the bytes the referee writes: every answer's body, counted as each
// handler writes it. Headers, TLS and what Cloud Run adds are not in it, so the network carries a
// little more than this says. "Now" is the mean over the last netWindow seconds.
//
// GET /net answers {"bps": bits a second now, "bytes": the total, "since": "start"}: the total
// since the referee started.
// Only the big screen reads it (net.js).

import (
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

const netWindow = 10 // seconds "now" is the mean of

type netSample struct {
	at    time.Time
	bytes int64
}

type netMeter struct {
	served atomic.Int64 // every body byte written, since the referee started
	now    func() time.Time

	mu      sync.Mutex
	samples []netSample // one a second, the oldest first, at most netWindow+1
}

func newNetMeter() *netMeter {
	m := &netMeter{now: time.Now}
	m.sample()
	return m
}

// wrap counts every byte h writes in an answer's body.
func (m *netMeter) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(&countingWriter{ResponseWriter: w, m: m}, r)
	})
}

type countingWriter struct {
	http.ResponseWriter
	m *netMeter
}

func (c *countingWriter) Write(b []byte) (int, error) {
	n, err := c.ResponseWriter.Write(b)
	c.m.served.Add(int64(n))
	return n, err
}

// Unwrap lets http.ResponseController reach the writer underneath.
func (c *countingWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// sample takes the count now; run calls it once a second.
func (m *netMeter) sample() {
	s := netSample{at: m.now(), bytes: m.served.Load()}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.samples = append(m.samples, s)
	if len(m.samples) > netWindow+1 {
		m.samples = m.samples[len(m.samples)-netWindow-1:]
	}
}

func (m *netMeter) run() {
	for range time.Tick(time.Second) {
		m.sample()
	}
}

type netView struct {
	Bps   int64  `json:"bps"`
	Bytes int64  `json:"bytes"`
	Since string `json:"since"`
}

func (m *netMeter) view() netView {
	m.mu.Lock()
	defer m.mu.Unlock()
	served := m.served.Load()
	v := netView{Bytes: served, Since: "start"}
	if len(m.samples) >= 2 {
		first, last := m.samples[0], m.samples[len(m.samples)-1]
		if d := last.at.Sub(first.at).Seconds(); d > 0 {
			v.Bps = int64(float64(last.bytes-first.bytes) * 8 / d)
		}
	}
	return v
}

func addNet(mux *http.ServeMux, m *netMeter) {
	mux.HandleFunc("GET /net", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(m.view())
	})
}
