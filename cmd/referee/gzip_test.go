package main

import (
	"compress/gzip"
	"io"
	"net/http/httptest"
	"testing"
	"time"
)

func getState(g *Game, ae string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "/state", nil)
	if ae != "" {
		r.Header.Set("Accept-Encoding", ae)
	}
	w := httptest.NewRecorder()
	g.ServeState(w, r)
	return w
}

func TestStateGzipAndPlain(t *testing.T) {
	g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	g.publish()
	plain := getState(g, "")
	if plain.Header().Get("Content-Encoding") != "" {
		t.Fatalf("plain read got Content-Encoding %q", plain.Header().Get("Content-Encoding"))
	}
	if plain.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("Vary = %q", plain.Header().Get("Vary"))
	}
	for _, ae := range []string{"gzip", "gzip, deflate, br", "deflate, gzip;q=0.5", "*"} {
		z := getState(g, ae)
		if z.Header().Get("Content-Encoding") != "gzip" || z.Header().Get("Vary") != "Accept-Encoding" {
			t.Fatalf("%q: headers %v", ae, z.Header())
		}
		if z.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("%q: Content-Type %q", ae, z.Header().Get("Content-Type"))
		}
		zr, err := gzip.NewReader(z.Body)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(zr)
		if string(got) != plain.Body.String() {
			t.Fatalf("%q: decompressed body differs from the plain one", ae)
		}
	}
}

func TestStateGzipRefused(t *testing.T) {
	g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	g.publish()
	for _, ae := range []string{"identity", "gzip;q=0", "br", "deflate"} {
		if z := getState(g, ae); z.Header().Get("Content-Encoding") != "" {
			t.Fatalf("%q: got gzip", ae)
		}
	}
}

func TestStateGzipFollowsTheTick(t *testing.T) {
	g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	g.publish()
	getState(g, "gzip")
	e := g.stateGz.Load()
	g.publish() // a new state: the cached gzip must not be served for it
	getState(g, "gzip")
	if e2 := g.stateGz.Load(); e2 == e || e2.src != g.stateJSON.Load() {
		t.Fatal("gzip was not rebuilt for the new state")
	}
}
