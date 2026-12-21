package main

import (
	"fmt"
	"html"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The address the guide hands out. The referee reads only the
// deterministic form (runServiceName), and status.url can be the other one. So the guide's own
// CAR_URL commands run here, against a stub gcloud that answers as a real one did for our
// referee, with the names changed.

// The shape of `gcloud run services describe referee --project=my-project --format=json`,
// read 2026-12-03T08:38:01Z with gcloud 594.0.0: the urls annotation is JSON in a string, and
// status.url is the short form. An attendee's project was not read.
const describeJSON = `{
  "metadata": {
    "annotations": {
      "run.googleapis.com/urls": "[\"https://my-taxi-123456789012.europe-west4.run.app\",\"https://my-taxi-wxyz5678gh-ez.a.run.app\"]"
    },
    "name": "my-taxi"
  },
  "status": {
    "address": {
      "url": "%[1]s"
    },
    "url": "%[1]s"
  }
}`

var codeBlock = regexp.MustCompile(`(?s)<pre><code>(.*?)</code></pre>`)

func TestGuideHandsOutAnAddressTheRefereeReads(t *testing.T) {
	const det = "https://my-taxi-123456789012.europe-west4.run.app"
	commands := 0
	pages, err := fs.Glob(webFS, "web/workshop/*.html")
	if err != nil || len(pages) == 0 {
		t.Fatalf("no guide pages: %v", err)
	}
	for _, page := range pages {
		b, err := webFS.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range codeBlock.FindAllStringSubmatch(string(b), -1) {
			code := html.UnescapeString(m[1])
			// An address written out on a page is one the referee can read.
			for _, u := range regexp.MustCompile(`https://[a-z0-9.-]+\.run\.app`).FindAllString(code, -1) {
				if _, ok := runServiceName(u); !ok {
					t.Errorf("%s shows %s, which names no service", page, u)
				}
			}
			if !strings.Contains(code, "CAR_URL=") {
				continue
			}
			commands++
			// status.url in each of the two forms.
			for _, status := range []string{"https://my-taxi-wxyz5678gh-ez.a.run.app", det} {
				got := runGuideCode(t, code, status)
				if name, ok := runServiceName(got); !ok || got != det {
					t.Errorf("%s: with status.url %s the guide hands out %q (service %q, readable %v); want %s", page, status, got, name, ok, det)
				}
			}
		}
	}
	if commands == 0 {
		t.Error("no guide page sets CAR_URL")
	}
}

// runGuideCode runs a page's commands in bash and returns the last line they print.
func runGuideCode(t *testing.T, code, status string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "describe.json"), []byte(fmt.Sprintf(describeJSON, status)), 0o644); err != nil {
		t.Fatal(err)
	}
	stub := `#!/bin/sh
case "$*" in
  "run services describe my-taxi --format json") cat "` + dir + `/describe.json" ;;
  "run services describe my-taxi --format value(status.url)") echo "` + status + `" ;;
  *) echo "stub gcloud: $*" >&2; exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gcloud"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-c", code)
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("the guide's commands failed: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	return lines[len(lines)-1]
}

// Step 5's note states the numbers pricing.go charges by default, and its 180 is the price of
// a stock car registered on the short form, which the referee cannot read.
func TestTunePageStatesThePrices(t *testing.T) {
	b, err := webFS.ReadFile("web/workshop/05-tune.html")
	if err != nil {
		t.Fatal(err)
	}
	p := defaultPricing()
	unread := p.price(&runRead{Err: "not a deterministic .run.app URL, so it names no service"})
	for _, want := range []string{
		fmt.Sprintf("%g points a vCPU and %g a GiB", p.PriceCPU, p.PriceGiB),
		fmt.Sprintf("pay %g of it, the rest of the world %g", p.Bands[bandEurope], p.Bands[bandFar]),
		fmt.Sprintf("Above %g vCPU, %g GiB or %d instances", p.CeilCPU, p.CeilGiB, p.CeilInstances),
		fmt.Sprintf("%g points a minute", unread.PerMin),
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("05-tune.html does not say %q", want)
		}
	}
}

// deploy-referee.sh passes the referee's region on every deploy, so step 2 names it.
func TestDeployPassesTheRegion(t *testing.T) {
	out, err, calls := runScript(t, "deploy-referee.sh", projectEnv, "--dry-run")
	if err != nil {
		t.Fatalf("dry run failed: %v\n%s", err, out)
	}
	found := false
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "+ gcloud run deploy referee ") {
			found = regexp.MustCompile(`--set-env-vars=\S.*,RUSH_REGION=europe-west4[ ,]`).MatchString(l)
		}
	}
	if !found {
		t.Errorf("the referee's env lacks RUSH_REGION=europe-west4:\n%s", out)
	}
	if strings.TrimSpace(calls) != "gcloud config get-value account" {
		t.Errorf("dry run called more than the account read:\n%s", calls)
	}
}

// Every deploy command in the guide names its maximum instances, within the ceiling: over it a
// taxi's fares add nothing, and what a new service gets with none named has not been read.
func TestGuideDeploysNameMaxInstances(t *testing.T) {
	pages, err := fs.Glob(webFS, "web/workshop/*.html")
	if err != nil {
		t.Fatal(err)
	}
	flag := regexp.MustCompile(`--max-instances[ =](\d+)(\s|$)`)
	deploys := 0
	for _, page := range pages {
		b, err := webFS.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range codeBlock.FindAllStringSubmatch(string(b), -1) {
			code := strings.ReplaceAll(html.UnescapeString(m[1]), "\\\n", " ") // one command a line
			for _, line := range strings.Split(code, "\n") {
				if !strings.Contains(line, "gcloud run deploy") {
					continue
				}
				deploys++
				n := 0
				if f := flag.FindStringSubmatch(line); f != nil {
					n, _ = strconv.Atoi(f[1])
				}
				if n < 1 || n > defaultCeilingInstances {
					t.Errorf("%s: %q names no --max-instances from 1 to %d", page, line, defaultCeilingInstances)
				}
			}
		}
	}
	if deploys < 2 { // step 3 and own car
		t.Errorf("found %d deploy commands in the guide; want the stock car's and the own car's", deploys)
	}
}
