package main

import (
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The commands of steps 2 and 4 as an attendee runs them: copied whole, pasted, answered
//. The shell reads its standard input here, the block first and
// the answer after it, as a terminal hands them over: a `read` that stands free in a block takes
// the block's next line for its answer, and these tests fail. gcloud and curl are stood in for.

// guideBlocks gives the command blocks of a page as the page hands them to the copy button.
func guideBlocks(t *testing.T, page string) []string {
	t.Helper()
	b, err := webFS.ReadFile("web/workshop/" + page)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range codeBlock.FindAllStringSubmatch(string(b), -1) {
		c := html.UnescapeString(m[1])
		c = strings.ReplaceAll(c, "{{referee}}", "https://referee.example")
		out = append(out, strings.ReplaceAll(c, "{{region}}", "europe-west4"))
	}
	return out
}

func blockWith(t *testing.T, page, part string) string {
	t.Helper()
	for _, c := range guideBlocks(t, page) {
		if strings.Contains(c, part) {
			return c
		}
	}
	t.Fatalf("%s has no command block with %q", page, part)
	return ""
}

// paste runs lines in one shell, read from its standard input, with gcloud and curl stood in
// for, and gives back what it printed and each call to the two, a line a call.
func paste(t *testing.T, shell, accounts string, lines ...string) (out, calls string) {
	t.Helper()
	path, err := exec.LookPath(shell)
	if err != nil {
		t.Skipf("no %s here", shell)
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	stubs := map[string]string{
		"gcloud": `#!/bin/sh
echo "gcloud $*" >> "` + log + `"
case "$*" in
  "billing accounts list --filter=open=true --format=value(name.basename())") printf '` + accounts + `' ;;
  "config get-value project") echo taxi-1-2 ;;
esac
`,
		"curl": `#!/bin/sh
echo "curl $*" >> "` + log + `"
case "$*" in *"/name") printf 'Quick Otter' ;; esac
`,
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(path)
	if shell == "zsh" {
		cmd.Args = append(cmd.Args, "-f") // no start-up files
	}
	cmd.Env = append(os.Environ(), "PATH="+dir+":/usr/bin:/bin", "CAR_URL=https://my-taxi-1.europe-west4.run.app")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("%s: %v\n%s", shell, err, b)
	}
	c, _ := os.ReadFile(log)
	return string(b), string(c)
}

var shells = []string{"bash", "zsh"}

// The billing account is looked up, and a person says which one: the page picks none by itself,
// not even when there is one, which can be their own card while the credit is on its way.
func TestLinkBlockNeverPicksAnAccount(t *testing.T) {
	block := blockWith(t, "02-setup.html", "gcloud billing projects link")
	const one, two = `01AAAA-BBBBBB-CCCCCC\n`, `01AAAA-BBBBBB-CCCCCC\n02DDDD-EEEEEE-FFFFFF\n`
	for _, sh := range shells {
		for _, c := range []struct{ name, accounts, answer, linked string }{
			{"none yet", ``, "true", ""},
			{"one, yes", one, "y", "01AAAA-BBBBBB-CCCCCC"},
			{"one, no", one, "n", ""},
			{"one, only Enter", one, "", ""},
			{"two, the second", two, "02DDDD-EEEEEE-FFFFFF", "02DDDD-EEEEEE-FFFFFF"},
			{"two, only Enter", two, "", ""},
		} {
			t.Run(sh+"/"+c.name, func(t *testing.T) {
				out, calls := paste(t, sh, c.accounts, block, c.answer, "echo after")
				link := regexp.MustCompile(`(?m)^gcloud billing projects link (.*)$`).FindAllStringSubmatch(calls, -1)
				if c.linked == "" {
					if len(link) != 0 || !strings.Contains(out, "Nothing is linked yet.") {
						t.Errorf("linked %v; want nothing, and the page to say so\n%s", link, out)
					}
				} else if len(link) != 1 || link[0][1] != "taxi-1-2 --billing-account="+c.linked {
					t.Errorf("linked %v; want taxi-1-2 to %s\n%s", link, c.linked, out)
				}
				if !strings.HasSuffix(out, "after\n") {
					t.Errorf("the line after the block did not run: %q", out)
				}
			})
		}
	}
}

// The other blocks of step 2: a project with a name of its own, and the two fixes that ask.
func TestProjectBlocksRunAsPasted(t *testing.T) {
	for _, sh := range shells {
		t.Run(sh, func(t *testing.T) {
			_, calls := paste(t, sh, "", blockWith(t, "02-setup.html", "gcloud projects create"), "echo after")
			m := regexp.MustCompile(`^gcloud projects create (\S+) --name=My taxi\ngcloud config set project (\S+)\n$`).FindStringSubmatch(calls)
			// Google's rule for a project ID: 6 to 30 characters, lowercase letters, digits and hyphens, a letter first.
			if m == nil || m[1] != m[2] || !regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`).MatchString(m[1]) {
				t.Errorf("the create block ran %q", calls)
			}
			_, calls = paste(t, sh, "", blockWith(t, "02-setup.html", "gcloud projects list"), "taxi-9")
			if calls != "gcloud projects list\ngcloud config set project taxi-9\ngcloud config set run/region europe-west4\n" {
				t.Errorf("the block for a project you have ran %q", calls)
			}
			_, calls = paste(t, sh, "", "BILLING=01AAAA", blockWith(t, "02-setup.html", "gcloud billing projects list"), "taxi-9")
			if calls != "gcloud billing projects list --billing-account=01AAAA\ngcloud config set project taxi-9\n" {
				t.Errorf("the block for the quota ran %q", calls)
			}
		})
	}
}

// Step 4's block asks for the join code and sends what is typed.
func TestRegisterBlockAsksForTheCode(t *testing.T) {
	block := blockWith(t, "04-join.html", "/register")
	for _, sh := range shells {
		t.Run(sh, func(t *testing.T) {
			out, calls := paste(t, sh, "", block, "blue42", "echo after")
			want := "curl -s https://referee.example/name\n" +
				"curl -s https://referee.example/register -H Content-Type: application/json " +
				`-d {"name":"Quick Otter","url":"https://my-taxi-1.europe-west4.run.app","code":"blue42"}` + "\n"
			if calls != want || !strings.HasPrefix(out, "Quick Otter\n") || !strings.HasSuffix(out, "after\n") {
				t.Errorf("ran %q\nprinted %q", calls, out)
			}
		})
	}
}

// No command of steps 2 to 4 holds a word an attendee has to replace: JOIN-CODE, YOUR-PROJECT-ID
// and YOU@EXAMPLE.COM were copied as they stood.
func TestStepCommandsHoldNoPlaceholder(t *testing.T) {
	word := regexp.MustCompile(`\b[A-Z]+[-@][A-Z][A-Z.-]+\b`)
	if !word.MatchString(`"code":"JOIN-CODE"`) || !word.MatchString("YOUR-PROJECT-ID") || !word.MatchString("YOU@EXAMPLE.COM") {
		t.Fatal("the pattern does not find the placeholders that were there")
	}
	for _, page := range []string{"02-setup.html", "03-deploy.html", "04-join.html"} {
		for _, c := range guideBlocks(t, page) {
			if m := word.FindString(c); m != "" {
				t.Errorf("%s: a command holds %s", page, m)
			}
		}
	}
}

// The claim note stands before the claim steps, and /join and step 4 say the same of the event
// log; /join and /watch say the same of a taxi that is gone.
func TestTrialSentencesStandWhereTheyMust(t *testing.T) {
	pages := webText(t)
	credit := pages["web/workshop/01-credit.html"]
	note, steps := strings.Index(credit, "Claim at your start, not before"), strings.Index(credit, "<ol>")
	if note < 0 || steps < 0 || note > steps || strings.Count(credit, "Claim at your start, not before") != 1 {
		t.Errorf("01-credit.html: the note is at %d, the claim steps at %d", note, steps)
	}
	const log = "The game records your taxi's moves under its game name: its answer times, its fares and what it pays."
	if !strings.Contains(pages["web/workshop/04-join.html"], `<p data-if="events">`+log) ||
		!strings.Contains(pages["web/join/index.html"], `id="events" hidden>`+log) {
		t.Error("step 4 and /join do not say the same of the event log")
	}
	gone := regexp.MustCompile(`const GONE = '([^']+)'`)
	j, w := gone.FindStringSubmatch(pages["web/join/join.js"]), gone.FindStringSubmatch(pages["web/watch/watch.js"])
	if j == nil || w == nil || j[1] != w[1] {
		t.Errorf("/join says %q and /watch says %q of a taxi that is gone", j, w)
	}
}
