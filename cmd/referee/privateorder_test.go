package main

import (
	"regexp"
	"strings"
	"testing"
)

// gcloudCommand is one gcloud command in a page's code block: from "gcloud" to the end of
// its <code> element, the "\" line breaks included.
var gcloudCommand = regexp.MustCompile(`(?s)gcloud [^<]*`)

// TestPrivateCarLetsTheDispatchInFirst: wherever a page tells an attendee to close the car to
// the public (remove allUsers from roles/run.invoker), the same page has already told them to
// let the dispatch call it (roles/run.invoker to the dispatch's service account). In the other
// order the car refuses the dispatch until the grant arrives, and misses its turns; Belgrade's
// report has one car that probably broke that way. The step in
// web/workshop/05-tune.html must be there for the test to mean anything.
func TestPrivateCarLetsTheDispatchInFirst(t *testing.T) {
	closes := 0
	for path, page := range webText(t) {
		granted := false
		for _, cmd := range gcloudCommand.FindAllString(page, -1) {
			invoker := strings.Contains(cmd, "roles/run.invoker")
			switch {
			case invoker && strings.Contains(cmd, "add-iam-policy-binding") && strings.Contains(cmd, "serviceAccount:"):
				granted = true
			case invoker && strings.Contains(cmd, "remove-iam-policy-binding") && strings.Contains(cmd, "allUsers"):
				closes++
				if !granted {
					t.Errorf("%s closes the car to the public before it lets the dispatch in:\n%s", path, cmd)
				}
			}
		}
	}
	if closes == 0 {
		t.Fatal("no page closes a car to the public: the private-car step in 05-tune.html was not found")
	}
}
