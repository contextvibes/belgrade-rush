package main

import (
	"strings"
	"testing"
)

// The laptop's way in with the room's code. The browser half, that
// the code from /w/<code> reaches step 4's commands and that the referee still refuses a wrong or
// missing code, is e2e/tests/joinlink.spec.js, which runs the guide's own block against the local
// referee.

// /w/<code> answers with the same page for any code, and the code is in neither the page nor a
// header: the referee writes it nowhere, as TestTheJoinCodeIsWrittenIntoNoPage asks of every page.
func TestLaptopLinkWritesTheCodeNowhere(t *testing.T) {
	const code = "tram-42-nowhere"
	c := siteConfig{Game: "X", JoinCode: code}
	right, wrong := siteGet(t, c, "/w/"+code), siteGet(t, c, "/w/not-the-code")
	if right.Code != 200 || wrong.Code != 200 {
		t.Fatalf("GET /w/<code>: %d and %d; want 200 for any code", right.Code, wrong.Code)
	}
	if right.Body.String() != wrong.Body.String() {
		t.Error("/w/ answers differently for the right code and a wrong one: it must check nothing")
	}
	for k, vs := range right.Header() {
		if strings.Contains(strings.Join(vs, " "), code) {
			t.Errorf("header %s holds the join code", k)
		}
	}
	if strings.Contains(right.Body.String(), code) {
		t.Error("the /w/ page holds the join code")
	}
	if !strings.Contains(right.Body.String(), "localStorage.setItem('rush.code'") || !strings.Contains(right.Body.String(), "location.replace('/workshop/')") {
		t.Error("the /w/ page no longer keeps the code for the guide and goes on to it")
	}
}

// An empty code is not sent as a join attempt: Enter in place of the code (the guide's way to a
// new name) prints that nothing was sent, and /register is not called (if it were
// sent, the referee would refuse it as a wrong or missing code).
func TestRegisterBlockSendsNothingWithoutACode(t *testing.T) {
	block := blockWith(t, "04-join.html", "/register")
	for _, sh := range shells {
		t.Run(sh, func(t *testing.T) {
			out, calls := paste(t, sh, "", block, "", "echo after")
			if calls != "curl -s https://referee.example/name\n" || !strings.Contains(out, "Nothing sent. Run it all again for another name.") {
				t.Errorf("ran %q\nprinted %q", calls, out)
			}
		})
	}
}
