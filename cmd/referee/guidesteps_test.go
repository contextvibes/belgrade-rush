package main

import (
	"fmt"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The steps are numbered once, in workshop.js's PAGES. Every file name, title, link and
// sentence that carries a number has to agree with it.

type guideStep struct {
	id, href, title string
	n, min, dur     int // min is -1 for a step after the 30-minute start
}

var pagesRow = regexp.MustCompile(`\{ id: '(\w+)', n: (\d+), href: '([^']+)', title: '([^']+)',(?: min: (\d+),)? dur: (\d+),`)

func guideSteps(t *testing.T) []guideStep {
	t.Helper()
	js, err := webFS.ReadFile("web/workshop/workshop.js")
	if err != nil {
		t.Fatal(err)
	}
	var steps []guideStep
	for _, m := range pagesRow.FindAllStringSubmatch(string(js), -1) {
		s := guideStep{id: m[1], href: m[3], title: m[4], min: -1}
		s.n, _ = strconv.Atoi(m[2])
		if m[5] != "" {
			s.min, _ = strconv.Atoi(m[5])
		}
		s.dur, _ = strconv.Atoi(m[6])
		steps = append(steps, s)
	}
	if want := len(regexp.MustCompile(`\bn: \d+,`).FindAllString(string(js), -1)); len(steps) != want || want == 0 {
		t.Fatalf("read %d of the %d numbered rows in PAGES", len(steps), want)
	}
	return steps
}

// The sentences that name a step by number, outside PAGES: which step (or two) each one means. A number
// in a file below that no row here covers fails the test, so a new sentence gets a row.
var stepMentions = []struct{ file, text, id string }{
	{"web/workshop/index.html", "Start at step %d", "credit"},
	{"web/workshop/index.html", "car in step %d,", "tune"},
	{"web/workshop/index.html", "advice in step %d,", "ai"},
	{"web/workshop/index.html", "token from step %d.", "join"},
	{"web/workshop/01-credit.html", `<a href="02-setup.html">step %d</a>`, "setup"},
	{"web/workshop/02-setup.html", `<a href="01-credit.html">step %d</a>`, "credit"},
	{"web/workshop/02-setup.html", "you can move in step %d.", "tune"},
	{"web/workshop/03-deploy.html", "you will trade in step %d.", "tune"},
	{"web/workshop/04-join.html", `<a href="03-deploy.html">step %d</a> again, in this terminal`, "deploy"},
	{"web/workshop/03-deploy.html", "Step %d's enable did not finish", "setup"},
	{"web/workshop/04-join.html", "steps %d and %d and your own car", "tune ai"},
	{"web/workshop/05-tune.html", `<a href="03-deploy.html">step %d</a>. Nobody`, "deploy"},
	{"web/workshop/05-tune.html", "grant from step %d: the dispatch", "deploy"},
	{"web/workshop/day-board.html", "Step %d</a> has the prices", "tune"},
	{"web/workshop/day-board.html", `the read grant from <a href="03-deploy.html">step %d</a> is missing`, "deploy"},
	{"web/workshop/own-car.html", `<a href="03-deploy.html">step %d</a>`, "deploy"},
	{"web/workshop/glossary.html", "Step %d suggests asking it", "ai"},
	{"web/workshop/troubleshooting.html", "Run step %d's <code>CAR_URL</code>", "deploy"},
	{"web/workshop/troubleshooting.html", "Run step %d's enable command", "setup"},
	{"web/style/index.html", "Step %d of ", "join"},
	{"../../docs/hosting.md", "and step %d of the guide shows it as a", "credit"},
	{"../../docs/hosting.md", "step %d shows the claim link", "credit"},
	{"../../docs/hosting.md", "without it, step %d says the link", "credit"},
	{"../../docs/hosting.md", "the region step %d of the guide names", "setup"},
	{"../../docs/hosting.md", "the guide's step %d deploys", "deploy"},
	{"../../docs/hosting.md", "registered by step %d's commands", "join"},
	{"../../docs/hosting.md", "steps %d and %d tell attendees to grant", "deploy tune"},
	{"../../infra/deploy-referee.sh", "steps %d and %d of the guide show it", "deploy tune"},
	{"../../infra/deploy-referee.sh", "# step %d shows the claim link", "credit"},
	{"../../infra/deploy-referee.sh", "the region step %d of the guide tells", "setup"},
	{"../../infra/deploy-referee.sh", "Step %d of the guide shows it", "credit"},
	{"../../infra/deploy-referee.sh", "none: step %d says the claim link", "credit"},
	{"../../infra/deploy-referee.sh", `echo "step %d shows the claim link`, "credit"},
	{"../../infra/deploy-referee.sh", "no credit link: step %d says", "credit"},
	{"../../infra/publish-car.sh", "guide's step %d shows it", "deploy"},
	{"../../e2e/tests/game.spec.js", "the guide's step %d does", "join"},
	{"../../docs/style-guide.md", "covers steps 1 to %d;", "join"},
	{"../../docs/style-guide.md", "steps %d and %d are", "tune ai"},
}

var stepNumber = regexp.MustCompile(`(?i)\bsteps?\s+\d`)

func TestStepNumbersAgreeWithPages(t *testing.T) {
	steps := guideSteps(t)
	number := map[string]int{}
	hrefs := map[string]guideStep{}
	timed, at := 0, 0
	for i, s := range steps {
		number[s.id], hrefs[s.href] = s.n, s
		if s.n != i+1 {
			t.Errorf("PAGES row %d is step %d", i+1, s.n)
		}
		if want := fmt.Sprintf("%02d-", s.n); !strings.HasPrefix(s.href, want) {
			t.Errorf("step %d's file is %s; want %s…", s.n, s.href, want)
		}
		b, err := webFS.ReadFile("web/workshop/" + s.href)
		if err != nil {
			t.Errorf("step %d: %v", s.n, err)
			continue
		}
		for _, want := range []string{fmt.Sprintf("<title>%d. %s</title>", s.n, s.title), `data-page="` + s.id + `"`, "<h1>" + s.title + "</h1>"} {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s lacks %q", s.href, want)
			}
		}
		if s.min >= 0 {
			if s.min != at || timed != i {
				t.Errorf("step %d starts at minute %d; the steps before it end at %d", s.n, s.min, at)
			}
			timed++
			at += s.dur
		}
	}
	if at > 30 {
		t.Errorf("the timed steps take %d minutes; a start takes 30", at)
	}

	// Every numbered file, and every link to one, is a step.
	numbered := regexp.MustCompile(`\b\d\d-[a-z]+\.html`)
	linkTo := regexp.MustCompile(`href="(?:/workshop/)?(\d\d-[a-z]+\.html)"[^>]*>\s*[Ss]tep (\d+)`)
	text := webText(t)
	for p, s := range text {
		if base := path.Base(p); numbered.MatchString(base) {
			if _, ok := hrefs[base]; !ok {
				t.Errorf("%s is not in PAGES", p)
			}
		}
		for _, f := range numbered.FindAllString(s, -1) {
			if _, ok := hrefs[f]; !ok {
				t.Errorf("%s names %s, which is not a step's file", p, f)
			}
		}
		for _, m := range linkTo.FindAllStringSubmatch(s, -1) {
			if m[2] != strconv.Itoa(hrefs[m[1]].n) {
				t.Errorf("%s: the link to %s says step %s", p, m[1], m[2])
			}
		}
	}
	// So do the tests that open a page, the README and the docs that came out of it.
	for _, f := range []string{"../../README.md", "../../docs/hosting.md", "../../docs/how-it-works.md", "../../e2e/tests/game.spec.js", "../../e2e/tests/names.spec.js", "../../e2e/tests/join.spec.js"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text[f] = string(b)
		for _, name := range numbered.FindAllString(string(b), -1) {
			if _, ok := hrefs[name]; !ok {
				t.Errorf("%s names %s, which is not a step's file", f, name)
			}
		}
	}
	for _, f := range []string{"../../infra/deploy-referee.sh", "../../infra/publish-car.sh", "../../docs/style-guide.md"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text[f] = string(b)
	}

	// Every sentence with a step's number says the number of the step it means.
	rest := map[string]string{}
	for p, s := range text {
		rest[p] = s
	}
	for _, m := range stepMentions {
		var ns []any
		for _, id := range strings.Fields(m.id) {
			ns = append(ns, number[id])
		}
		want := fmt.Sprintf(m.text, ns...)
		if !strings.Contains(rest[m.file], want) {
			t.Errorf("%s does not say %q (PAGES numbers %q %v)", m.file, want, m.id, ns)
		}
		rest[m.file] = strings.ReplaceAll(rest[m.file], want, "")
	}
	for p, s := range rest {
		if !strings.HasSuffix(p, ".html") && !strings.HasPrefix(p, "../../") {
			continue // workshop.js takes its numbers from PAGES
		}
		for _, at := range stepNumber.FindAllStringIndex(s, -1) {
			t.Errorf("%s: %q names a step and is not in stepMentions", p, s[at[0]:min(len(s), at[1]+30)])
		}
	}

	// The figures that count the steps: the home page's route and readout, the style page.
	home := text["web/workshop/index.html"]
	stops := regexp.MustCompile(`<g( class="later")? transform="[^"]*"><circle r="13"/><text y="5">(\d+)</text></g>`).FindAllStringSubmatch(home, -1)
	if len(stops) != len(steps) {
		t.Errorf("the home page draws %d stops; PAGES has %d steps", len(stops), len(steps))
	}
	for i, m := range stops {
		if m[2] != strconv.Itoa(i+1) || (m[1] != "") != (i >= timed) {
			t.Errorf("the home page's stop %d is drawn as %q; %d steps are in the 30 minutes", i+1, m[0], timed)
		}
	}
	words := []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight"}
	for _, want := range []struct{ p, s string }{
		{"web/workshop/index.html", fmt.Sprintf("<span>Steps</span><b>%02d</b>", timed)},
		{"web/workshop/index.html", "30 minutes: " + words[timed] + " steps,"},
		{"web/workshop/index.html", "a route of " + words[len(steps)] + " stops"},
		{"web/style/index.html", fmt.Sprintf("<span>Steps</span><b>%02d</b>", timed)},
		{"web/style/index.html", "the " + words[timed] + " of the 30-minute start solid, the " + words[len(steps)-timed] + " after it dashed"},
		{"web/style/index.html", fmt.Sprintf("of %d done", timed)},
		{"web/style/index.html", fmt.Sprintf("Step %d of %d ", number["join"], timed)},
		{"../../docs/style-guide.md", fmt.Sprintf(`"N of %d done"`, timed)},
		{"../../docs/style-guide.md", "route with " + words[len(steps)] + " stops,** the " + words[timed] + " of"},
	} {
		if !strings.Contains(text[want.p], want.s) {
			t.Errorf("%s does not say %q", want.p, want.s)
		}
	}
}

// The guided starts are settings (-event-day, -event-zone, -event-starts), which the referee
// writes into config.js; no page and no script spells one out, and the agenda's times are
// computed from them (e2e/tests/agenda.spec.js runs the script).
func TestStartsAreSettings(t *testing.T) {
	start := regexp.MustCompile(`\b[012]?\d:[0-5]\d\b`)
	for p, s := range webText(t) {
		if !strings.HasPrefix(p, "web/workshop/") || !(strings.HasSuffix(p, ".html") || strings.HasSuffix(p, ".js")) {
			continue
		}
		// T00:00:00 is midnight on the starts' day, which markStart reads; not a start.
		if found := start.FindAllString(strings.ReplaceAll(s, "T00:00:00", ""), -1); len(found) > 0 {
			t.Errorf("%s spells out %q; the referee's -event-starts sets the starts", p, found)
		}
	}
	js := webText(t)["web/workshop/workshop.js"]
	if !strings.Contains(js, "const STARTS = { day: cfg.day, utc: cfg.utc, at: cfg.starts ? cfg.starts.split(',') : [] };") {
		t.Error("workshop.js does not take STARTS from config.js")
	}
	none := string(siteConfig{Game: "X", Day: "2030-01-05", UTC: "+01:00"}.js())
	if strings.Contains(none, "starts") || strings.Contains(none, "2030") {
		t.Errorf("config.js without starts: %s", none)
	}
	two := string(siteConfig{Game: "X", Day: "2030-01-05", UTC: "+01:00", Starts: "11:00,14:00"}.js())
	for _, want := range []string{`"starts":"11:00,14:00"`, `"day":"2030-01-05"`, `"utc":"+01:00"`} {
		if !strings.Contains(two, want) {
			t.Errorf("config.js with starts lacks %s: %s", want, two)
		}
	}
}

// The claim may make a project for the person; step 1 says to ignore it, and the claim window
// opens "before 12:00", so the sentences that carry it say "opens", not "opens at".
func TestCreditClaimWording(t *testing.T) {
	b, err := os.ReadFile("web/workshop/01-credit.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if want := "The claim may also make a project for you. Ignore it: make your own in"; !strings.Contains(s, want) {
		t.Errorf("01-credit.html does not say %q", want)
	}
	if strings.Contains(s, "window opens at") {
		t.Error(`01-credit.html says "window opens at"; the window opens before a time, so say "opens"`)
	}
}

// "Is my car answering?" is for the taxi a person deploys on their own Cloud Run, not for a hosted
// taxi, and the two are kept apart in the browser's storage. The referee says which is which on /state (class), and the guide refuses a hosted
// taxi on that, never on the name, and keeps the name under a key of its own, not the join page's.
func TestCarCheckRefusesAHostedTaxi(t *testing.T) {
	g := NewGame(map[string]*Route{}, "straight", 20, time.Second)
	if _, err := g.Register("Phone", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Register("Car", "https://car-abc-ew.a.run.app", ""); err != nil {
		t.Fatal(err)
	}
	got := stateClasses(t, g)
	if got["Phone"] != classHosted || got["Car"] != classOwn {
		t.Fatalf("/state classes %v; the guide's check relies on hosted and own", got)
	}
	js := webText(t)["web/workshop/workshop.js"]
	for _, want := range []string{
		"v.class === 'hosted'",
		"That is a hosted taxi; this check is for the taxi you deploy yourself.",
		"localStorage.getItem('rush.car')",
		"localStorage.setItem('rush.car'",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("workshop.js does not contain %q", want)
		}
	}
	if strings.Contains(js, "rush.name") {
		t.Error("workshop.js reads or writes 'rush.name', the join page's key for a hosted taxi's name")
	}
}
