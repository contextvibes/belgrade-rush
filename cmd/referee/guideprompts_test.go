package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Step 6's prompts carry facts that live elsewhere: the prices of pricing.go and the request,
// answers and deploy command of own-car.html. They have to say the same.
func TestGeminiPromptsMatchTheGame(t *testing.T) {
	ai, err := webFS.ReadFile("web/workshop/06-ai.html")
	if err != nil {
		t.Fatal(err)
	}
	// A prompt is wrapped by hand, so its line breaks count as spaces.
	flat := strings.Join(strings.Fields(string(ai)), " ")
	p := defaultPricing()
	for _, want := range []string{
		fmt.Sprintf("%g points a vCPU and %g a GiB", p.PriceCPU, p.PriceGiB),
		fmt.Sprintf("pay %g of it, the rest of the world %g", p.Bands[bandEurope], p.Bands[bandFar]),
		fmt.Sprintf("Above %g vCPU, %g GiB or %d instances", p.CeilCPU, p.CeilGiB, p.CeilInstances),
		`href="https://aistudio.google.com/" target="_blank" rel="noopener"`,
		"Paste no key and no token",
		"Read the code before you deploy it",
		"cannot be applied to AI Studio",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("06-ai.html does not say %q", want)
		}
	}
	own, err := webFS.ReadFile("web/workshop/own-car.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range []string{"What you receive", "What you answer", "Deploy from source on Cloud Run"} {
		_, after, ok := strings.Cut(string(own), "<h2>"+section+"</h2>")
		m := codeBlock.FindStringSubmatch(after)
		if !ok || m == nil {
			t.Fatalf("own-car.html has no code under %q", section)
		}
		if !strings.Contains(string(ai), m[1]) {
			t.Errorf("06-ai.html does not carry own-car.html's %q as written:\n%s", section, m[1])
		}
	}
	for _, gone := range []string{"dashboard", "not built", "Steer"} {
		if strings.Contains(string(ai), gone) {
			t.Errorf("06-ai.html still says %q", gone)
		}
	}
}

// The credit's hours (when it opens, how long it lasts, when the game and the guide stop) are set once, in
// workshop.js's CREDIT, and every page that speaks of finishing later shows them. No hours and no date are set
// there: how long the credit lasts is the referee's -credit-lasts, and an event fills in the others.
func TestCreditFactsAreSetOnce(t *testing.T) {
	fact := regexp.MustCompile(`(?i)\b\d+ hours\b|\b1[78]:00\b|\b\d{1,2} (january|february|march|april|may|june|july|august|september|october|november|december)\b`)
	for p, s := range webText(t) {
		if !strings.HasPrefix(p, "web/workshop/") {
			continue
		}
		found := fact.FindAllString(s, -1)
		if strings.HasSuffix(p, "workshop.js") {
			if len(found) != 0 || !strings.Contains(s, "const CREDIT = { opens: '', lasts: cfg.creditLasts, gameEnds: '' };") ||
				!strings.Contains(s, "creditLasts: CREDIT.lasts,") || !strings.Contains(s, "gameEnds: CREDIT.gameEnds,") {
				t.Errorf("%s: %v; want the one CREDIT line, its length from config.js and no hours or date of its own", p, found)
			}
		} else if len(found) > 0 {
			t.Errorf("%s spells out %q; CREDIT in workshop.js sets it", p, found)
		}
	}
	// The credit lasts from each claim; no page gives it one end for all.
	for p, s := range webText(t) {
		if strings.Contains(s, "17:00") || strings.Contains(s, "Use your credit before") || strings.Contains(s, "creditEnds") {
			t.Errorf("%s still gives the credit one end for everyone", p)
		}
	}
	const creditLasts = `<span data-if="creditLasts">Your credit lasts <span data-fill="creditLasts">a set time</span> from when you claim it. The claim page says when yours ends.</span>`
	const gameEnds = `<span data-if="gameEnds">The game and this guide stop at <span data-fill="gameEnds">`
	for _, w := range []struct{ page, want string }{
		{"01-credit.html", `data-fill="creditOpens"`},
		{"01-credit.html", creditLasts},
		{"01-credit.html", `<span data-unless="creditLasts">The claim page says when yours ends.</span>`},
		{"index.html", creditLasts},
		{"index.html", gameEnds},
		{"index.html", "Copy what you want to keep.</span> Delete your service when you are done."},
		{"04-join.html", creditLasts},
		{"04-join.html", gameEnds},
		{"own-car.html", gameEnds},
	} {
		b, err := webFS.ReadFile("web/workshop/" + w.page)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(strings.Fields(string(b)), " "), w.want) {
			t.Errorf("%s does not say %q", w.page, w.want)
		}
	}
}

// How long the credit lasts reaches the guide through config.js only when it is set.
func TestCreditLastsIsASetting(t *testing.T) {
	if js := string(siteConfig{Game: "X", CreditLasts: "6 hours"}.js()); !strings.Contains(js, `"creditLasts":"6 hours"`) {
		t.Errorf("config.js lacks the credit's length: %s", js)
	}
	if js := string(siteConfig{Game: "X"}.js()); strings.Contains(js, "creditLasts") {
		t.Errorf("config.js gives a credit length nobody set: %s", js)
	}
}

// Cheap, fast and good say what the game does: the deadline and the private factor are the code's
// defaults, and no page promises points for a bigger service.
func TestCheapFastGoodMatchTheGame(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`flag\.Duration\("timeout", (\d+)\*time\.Millisecond,`).FindStringSubmatch(string(src))
	if m == nil {
		t.Fatal("main.go has no -timeout default in milliseconds")
	}
	ms, factor := m[1]+" ms", fmt.Sprintf("%g times", defaultPrivateFactor)
	pages := webText(t)
	for _, w := range []struct{ page, want string }{
		{"index.html", "Cheap, fast and good: find your own balance."},
		// The title says 30 minutes, so the line under it promises what the 30 minutes hold; Gemini is
		// step 6, after the start.
		{"index.html", `<p class="lede">Deploy a taxi brain on Cloud Run and race everyone in the room on one Google Map of the city. Cheap, fast and good: find your own balance.</p>`},
		// The glossary's card promises no more than the glossary holds.
		{"index.html", "<p>Short meanings for the words on these pages.</p>"},
		{"index.html", "Every vCPU, gigabyte and instance you reserve costs points each minute. Give your taxi only what it needs."},
		{"index.html", "The dispatch waits " + ms + " for each answer. The distance to your region decides most of your answer time."},
		{"index.html", "A private taxi earns " + factor + " each fare, and a smarter car wastes less driving."},
		{"05-tune.html", "An answer after " + ms + " is a"},
		{"05-tune.html", factor + " each fare"},
		{"05-tune.html", "each fare is worth " + factor + " as much"},
		{"06-ai.html", "An answer after " + ms + " is a missed turn"},
		{"06-ai.html", "earns " + factor + " each fare"},
		{"own-car.html", "within " + ms},
		{"referee-and-taxi.html", "within " + ms},
		{"glossary.html", "the dispatch's " + ms},
		{"troubleshooting.html", "Answers arrive after " + ms},
		{"day-board.html", "earns " + factor + " each fare"},
		{"05-tune.html", fmt.Sprintf("It looks every %g minutes", defaultReadEvery.Minutes())},
	} {
		if !strings.Contains(strings.Join(strings.Fields(pages["web/workshop/"+w.page]), " "), w.want) {
			t.Errorf("%s does not say %q", w.page, w.want)
		}
	}
	number := regexp.MustCompile(`\b(\d+ ms|[\d.]+ times)\b`)
	// The guide says to find your own balance. The big screen alone may say the saying,
	// "pick two", on its intro.
	pick := regexp.MustCompile(`(?i)pick two|fast or good|<span>Pick</span>`)
	const bigScreen = "web/index.html"
	if !strings.Contains(pages[bigScreen], "Fast, cheap, good: pick two.") {
		t.Errorf("%s does not say the saying; the intro's line is \"Fast, cheap, good: pick two.\"", bigScreen)
	}
	for p, s := range pages {
		if m := pick.FindString(s); m != "" && p != bigScreen {
			t.Errorf("%s still says %q; the line is to find your own balance", p, m)
		}
		if !strings.HasPrefix(p, "web/workshop/") {
			continue
		}
		for _, n := range number.FindAllString(s, -1) {
			if n != ms && n != factor {
				t.Errorf("%s says %q; the code's defaults are %q and %q", p, n, ms, factor)
			}
		}
		for _, gone := range []string{"lose points", "More taxis", "Fewer taxis", "bigger fleet", "deeper thinking"} {
			if strings.HasSuffix(p, ".html") && strings.Contains(s, gone) {
				t.Errorf("%s still says %q", p, gone)
			}
		}
	}
	// The grant comes before the door closes, and both name the fill, not an account.
	tune := pages["web/workshop/05-tune.html"]
	grant, closed := strings.Index(tune, "{{refereeSa}}"), strings.Index(tune, "remove-iam-policy-binding my-taxi")
	if grant < 0 || closed < grant {
		t.Errorf("05-tune.html: the referee's grant is at %d and the removal at %d; want the grant first", grant, closed)
	}
}

// Step 5's example is a step down in size: by the code's prices it costs less than the stock car, and the
// page says both costs. Both have the one instance of the deploy step.
func TestTuneExampleCostsLessThanTheStockCar(t *testing.T) {
	b, err := webFS.ReadFile("web/workshop/05-tune.html")
	if err != nil {
		t.Fatal(err)
	}
	tune := strings.Join(strings.Fields(string(b)), " ")
	m := regexp.MustCompile(`<h2>Change one setting</h2> <div class="code"><pre><code>gcloud run services update my-taxi --cpu (\S+) --memory (\S+) --concurrency 1</code>`).FindStringSubmatch(tune)
	if m == nil {
		t.Fatal("05-tune.html's example does not set the CPU, the memory and a concurrency of 1")
	}
	cpu, err := parseCPU(m[1])
	if err != nil {
		t.Fatal(err)
	}
	gib, err := parseMemoryGiB(m[2])
	if err != nil {
		t.Fatal(err)
	}
	p := defaultPricing()
	example, stock := p.cost(cpu, gib, 1, bandNear), p.cost(runDefaultCPU, runDefaultMemoryGiB, 1, bandNear)
	if example >= stock {
		t.Errorf("the example costs %g points a minute, the stock car %g; want it below", example, stock)
	}
	if want := fmt.Sprintf("%g points a minute in <code>europe-west4</code>, against %g for the stock car", example, stock); !strings.Contains(tune, want) {
		t.Errorf("05-tune.html does not say %q", want)
	}
}
