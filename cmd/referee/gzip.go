package main

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"
)

// /state is about 92 kB at 250 taxis and every phone reads it every 1.5 s, which is 123 Mbit/s
// (from a load check). Gzip takes it to a fraction. It is made once per
// published state, by the first poll that asks, and kept for the rest: 250 phones cost one
// compression a tick, not 250.

// gzipLevel is gzip.BestSpeed: the referee runs on one vCPU with a 250 ms tick, and a higher level
// would take that CPU from the tick for a small further saving on JSON this repetitive.
const gzipLevel = gzip.BestSpeed

type stateGzEntry struct {
	src *[]byte // the stateJSON this was made from
	gz  []byte
}

// stateGzipped returns the gzip of b, which must be the current stateJSON pointer. Polls that
// arrive together wait for one compression rather than each making their own.
func (g *Game) stateGzipped(b *[]byte) []byte {
	if e := g.stateGz.Load(); e != nil && e.src == b {
		return e.gz
	}
	g.stateGzMu.Lock()
	defer g.stateGzMu.Unlock()
	if e := g.stateGz.Load(); e != nil && e.src == b {
		return e.gz
	}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzipLevel)
	zw.Write(*b)
	zw.Close()
	e := &stateGzEntry{src: b, gz: buf.Bytes()}
	g.stateGz.Store(e)
	return e.gz
}

// acceptsGzip reports whether the request's Accept-Encoding lists gzip (or *) with a q above 0.
func acceptsGzip(r *http.Request) bool {
	for _, h := range r.Header.Values("Accept-Encoding") {
		for _, part := range strings.Split(h, ",") {
			name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
			name = strings.ToLower(strings.TrimSpace(name))
			if name != "gzip" && name != "*" {
				continue
			}
			q := 1.0
			if k, v, ok := strings.Cut(strings.TrimSpace(params), "="); ok && strings.EqualFold(strings.TrimSpace(k), "q") {
				if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					q = f
				}
			}
			if q > 0 {
				return true
			}
		}
	}
	return false
}
