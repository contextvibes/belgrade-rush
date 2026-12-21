package main

import (
	"testing"
	"time"
)

// A taxi registered with no URL is hosted: the URL check lets it
// through, it gets a token, and its class survives a snapshot and a restore.
func TestRegisterWithoutURL(t *testing.T) {
	for _, suffix := range []string{"", ".run.app"} {
		if badURL("", suffix) {
			t.Fatalf("badURL(%q, %q) = true, want an empty URL accepted", "", suffix)
		}
	}
	if !badURL("ftp://x.run.app", ".run.app") || badURL("https://x.run.app", ".run.app") {
		t.Fatal("badURL no longer checks a URL that is sent")
	}

	g := NewGame(nil, "test", 1, time.Second)
	v, err := g.Register("phone", "", "")
	if err != nil || v.Token == "" {
		t.Fatalf("Register with no URL: token %q, err %v", v.Token, err)
	}
	if v.Class != classHosted {
		t.Fatalf("class %q, want %q", v.Class, classHosted)
	}
	if _, err := g.Register("phone", "", v.Token); err != nil || v.Class != classHosted {
		t.Fatalf("re-register with no URL: class %q, err %v; want it kept", v.Class, err)
	}

	s := g.Snapshot()
	if len(s.Vehicles) != 1 || s.Vehicles[0].Class != classHosted {
		t.Fatalf("snapshot vehicles %+v, want one of class %q", s.Vehicles, classHosted)
	}
	g2 := NewGame(nil, "test", 1, time.Second)
	g2.Restore(s)
	if r := g2.vehicles["phone"]; r == nil || r.Class != classHosted {
		t.Fatalf("restored %+v, want class %q", r, classHosted)
	}
}
