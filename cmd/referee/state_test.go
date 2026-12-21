package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A poll must not wait for the game lock: it is served from the tick's copy.
func TestStateServedWithoutLock(t *testing.T) {
	g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	g.publish()
	g.mu.Lock() // a tick, or a brain's answer, holds the lock
	done := make(chan int, 1)
	go func() {
		rec := httptest.NewRecorder()
		g.ServeState(rec, httptest.NewRequest("GET", "/state", nil))
		done <- rec.Code
	}()
	select {
	case code := <-done:
		g.mu.Unlock()
		if code != 200 {
			t.Fatalf("status %d", code)
		}
	case <-time.After(time.Second):
		g.mu.Unlock()
		t.Fatal("GET /state waited for the game lock")
	}
}

// The bytes change at a tick, not at a poll.
func TestStateBuiltOncePerTick(t *testing.T) {
	g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	g.publish()
	if _, err := g.Register("Ana", "https://a.example", ""); err != nil {
		t.Fatal(err)
	}
	get := func() string {
		rec := httptest.NewRecorder()
		g.ServeState(rec, httptest.NewRequest("GET", "/state", nil))
		return rec.Body.String()
	}
	if strings.Contains(get(), `"Ana"`) {
		t.Fatal("a poll built a new state before the tick")
	}
	g.publish()
	if !strings.Contains(get(), `"Ana"`) {
		t.Fatal("the tick's state does not show the new vehicle")
	}
}
