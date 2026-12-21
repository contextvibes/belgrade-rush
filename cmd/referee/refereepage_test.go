package main

import (
	"reflect"
	"strings"
	"testing"
)

// The page that explains the game's parts and its interface, "The referee and your taxi", names the
// wire contract as game.go has it: every field of the request, the answer's action, and the three
// actions. A field renamed or added in the contract fails here until the page says it too.
func TestRefereePageNamesTheContract(t *testing.T) {
	b, err := webFS.ReadFile("web/workshop/referee-and-taxi.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	var names []string
	for _, v := range []any{MoveReq{}, MoveResp{}} {
		ty := reflect.TypeOf(v)
		names = append(names, ty.Name())
		for i := 0; i < ty.NumField(); i++ {
			tag := strings.Split(ty.Field(i).Tag.Get("json"), ",")[0]
			if ty == reflect.TypeOf(MoveResp{}) && tag != "action" {
				continue // passenger and landmark ride with their actions, which the page names
			}
			names = append(names, tag)
		}
	}
	names = append(names, "pickup", "goto", "wait", "POST /move", "POST /t/{id}/move", "GET /state")
	for _, n := range names {
		if !strings.Contains(page, "<code>"+n+"</code>") && !strings.Contains(page, ">"+n+"<") {
			t.Errorf("referee-and-taxi.html does not name %q as code", n)
		}
	}
	if len(names) < 12 {
		t.Fatalf("read %d names from the contract; the reader missed MoveReq or MoveResp", len(names))
	}
	// It is on the guide's list of pages, and the home page and the glossary link to it.
	for f, want := range map[string]string{
		"web/workshop/workshop.js":   "href: 'referee-and-taxi.html', title: 'The dispatch and your taxi'",
		"web/workshop/index.html":    `<a href="referee-and-taxi.html"><h3>The dispatch and your taxi`,
		"web/workshop/glossary.html": `<a href="referee-and-taxi.html#interface">`,
	} {
		if s, _ := webFS.ReadFile(f); !strings.Contains(string(s), want) {
			t.Errorf("%s lacks %q", f, want)
		}
	}
}
