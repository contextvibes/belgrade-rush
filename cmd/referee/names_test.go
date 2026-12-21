package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Every name the lists can make is one the register check accepts and the screen can hold,
// and nothing typed gets through: free text never reaches the screen.
func TestNamesAreGeneratedOrRefused(t *testing.T) {
	for _, list := range [][]string{nameAdjectives, nameNouns} {
		seen := map[string]bool{}
		for _, w := range list {
			if seen[w] || w == "" || strings.ContainsAny(w, " -") || w[:1] != strings.ToUpper(w[:1]) || w[1:] != strings.ToLower(w[1:]) {
				t.Errorf("word %q is a duplicate, empty, has a space or hyphen, or is not capitalised", w)
			}
			seen[w] = true
		}
	}
	if n := len(nameAdjectives) * len(nameNouns); n < 2000 {
		t.Errorf("%d possible names; a room of 300 would meet too many taken ones", n)
	}
	for _, a := range nameAdjectives {
		for _, n := range nameNouns {
			if name := a + " " + n; !validName(name) || len([]rune(name)) > 24 {
				t.Fatalf("%q: valid %v, length %d; want valid and at most 24", name, validName(name), len([]rune(name)))
			}
		}
	}
	for i := 0; i < 200; i++ {
		if name := randomName(); !validName(name) {
			t.Fatalf("randomName gave %q, which validName refuses", name)
		}
	}
	for _, free := range []string{"", "phone", "Player-001", "Quick", "Quick Otter ", " Quick Otter", "Quick  Otter",
		"quick otter", "Otter Quick", "Quick Otter Extra", "Quick Ottér", "<b>Quick</b> Otter", "Quick\tOtter"} {
		if validName(free) {
			t.Errorf("validName(%q) = true; want free text refused", free)
		}
	}
}

// GET /name offers a name of the form, a different one now and then, and skips a taken one.
func TestServeNameOffersFreeNames(t *testing.T) {
	g := NewGame(nil, "test", 1, time.Second)
	h := serveName(g)
	got := map[string]bool{}
	for i := 0; i < 50; i++ {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("GET", "/name", nil))
		name := w.Body.String()
		if w.Code != 200 || !validName(name) || strings.HasSuffix(name, "\n") {
			t.Fatalf("GET /name: status %d, body %q; want 200 and a name of the form, no newline", w.Code, name)
		}
		got[name] = true
	}
	if len(got) < 10 {
		t.Fatalf("50 calls gave %d different names; want a re-roll to differ", len(got))
	}
	for n := range got {
		if _, err := g.Register(n, "", ""); err != nil {
			t.Fatalf("Register(%q): %v", n, err)
		}
	}
	for i := 0; i < 50; i++ {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("GET", "/name", nil))
		if g.NameTaken(w.Body.String()) {
			t.Fatalf("GET /name offered %q, which a taxi already has", w.Body.String())
		}
	}
}
