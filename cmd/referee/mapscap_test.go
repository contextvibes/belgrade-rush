package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The daily cap on map loads is a number the host applies with infra/set-maps-cap.sh. The number the README writes down and gives its reason
// for must be the number the script sets, the script must change nothing without --apply, and
// it must stay runnable.
func TestMapsCapInTheREADMEIsTheOneTheScriptSets(t *testing.T) {
	script, err := os.ReadFile("../../infra/set-maps-cap.sh")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`CAP="\$\{CAP:-(\d+)\}"`).FindSubmatch(script)
	if m == nil {
		t.Fatal("infra/set-maps-cap.sh has no CAP default")
	}
	n := string(m[1])
	if !strings.Contains(string(readme), "**"+n+" map loads a day**") {
		t.Errorf("README.md does not say %q: the script sets a number the README does not write down", "**"+n+" map loads a day**")
	}
	for _, want := range []string{"BillableDefaultPerDayPerProject", "maps-backend.googleapis.com"} {
		if !strings.Contains(string(script), want) || !strings.Contains(string(readme), want) {
			t.Errorf("%s is not in both the script and the README", want)
		}
	}
	if !strings.Contains(string(script), `if [[ $APPLY == 1 ]]; then`) || strings.Contains(string(script), "APPLY=1; ") {
		t.Error("the script must change a quota only behind --apply")
	}
	if fi, err := os.Stat("../../infra/set-maps-cap.sh"); err != nil || fi.Mode()&0o100 == 0 {
		t.Errorf("infra/set-maps-cap.sh is not executable: %v", err)
	}
}
