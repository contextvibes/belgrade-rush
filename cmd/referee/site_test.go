package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func siteGet(t *testing.T, c siteConfig, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	addSite(mux, c)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	return w
}

// The game's name reaches the pages from one setting, and nothing else carries it.
func TestGameNameComesFromTheSetting(t *testing.T) {
	for _, name := range []string{"Test Rush", "Belgrade Rush"} {
		w := siteGet(t, siteConfig{Game: name}, "/workshop/config.js")
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"game":"`+name+`"`) {
			t.Fatalf("config.js for %q: status %d, body %q", name, w.Code, w.Body.String())
		}
	}
	w := siteGet(t, siteConfig{Game: "X", Region: "europe-west4"}, "/workshop/config.js")
	if got := w.Body.String(); got != `window.RUSH = {"game":"X","region":"europe-west4"};`+"\n" {
		t.Fatalf("config.js = %q, want only the values that are set", got)
	}
}

// The guide is at /workshop/; there is no other.
func TestGuideIsAtWorkshop(t *testing.T) {
	if _, err := fs.Stat(webFS, "web/guide"); err == nil {
		t.Fatal("web/guide is still embedded")
	}
	for _, path := range []string{"/", "/workshop/", "/workshop/01-credit.html", "/style/", "/tokens.css", "/fonts/fonts.css"} {
		if w := siteGet(t, siteConfig{Game: "X"}, path); w.Code != 200 {
			t.Fatalf("GET %s: status %d, want 200", path, w.Code)
		}
	}
}

// No step names a session winner: a start takes 30 minutes and names no winner, and the day
// board keeps the score.
func TestNoWinnerStep(t *testing.T) {
	if w := siteGet(t, siteConfig{Game: "X"}, "/workshop/day-board.html"); w.Code != 200 {
		t.Fatalf("GET /workshop/day-board.html: status %d, want 200", w.Code)
	}
	if _, err := fs.Stat(webFS, "web/workshop/06-winner.html"); err == nil {
		t.Fatal("web/workshop/06-winner.html is still embedded")
	}
	// "45 min" is allowed: the session takes 45 minutes.
	winner := regexp.MustCompile(`(?i)winner`)
	for p, text := range webText(t) {
		if strings.HasPrefix(p, "web/workshop/") {
			if m := winner.FindString(text); m != "" {
				t.Errorf("%s still says %q", p, m)
			}
		}
	}
}

// webText returns every embedded page, stylesheet and script, by path.
func webText(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := fs.WalkDir(webFS, "web", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasSuffix(p, ".html") || strings.HasSuffix(p, ".css") || strings.HasSuffix(p, ".js") {
			b, err := fs.ReadFile(webFS, p)
			if err != nil {
				return err
			}
			out[p] = string(b)
		}
		return nil
	})
	if err != nil || len(out) == 0 {
		t.Fatalf("reading the embedded site: %d files, err %v", len(out), err)
	}
	return out
}

// No page, stylesheet or script names the game or a city: the name is the setting's.
func TestNoCityInTheSite(t *testing.T) {
	city := regexp.MustCompile(`(?i)belgrade|beograd|city rush\b`)
	// The fallback name for a referee started without -game, in the two scripts that read it,
	// and the placeholder the home page shows until its script has run.
	fallback := regexp.MustCompile(`'City Rush'|<span data-fill="game">City Rush</span>|<h1 id="game">City Rush</h1>`)
	for p, s := range webText(t) {
		if m := city.FindString(fallback.ReplaceAllString(s, "")); m != "" {
			t.Errorf("%s names %q; the game's name comes from -game alone", p, m)
		}
	}
}

var (
	styleBlock = regexp.MustCompile(`(?s)<style[^>]*>(.*?)</style>`)
	comment    = regexp.MustCompile(`(?s)/\*.*?\*/`)
	rawColour  = regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|\b(?:rgb|rgba|hsl|hsla)\(`)
	fontDecl   = regexp.MustCompile(`(?:^|[;{\s])(font|font-size)\s*:\s*([^;}]+)`)
	spaceDecl  = regexp.MustCompile(`(?:^|[;{\s])(margin|padding|gap|row-gap|column-gap)(?:-(?:top|right|bottom|left))?\s*:\s*([^;}]+)`)
	// What a spacing value may be made of: a space token, zero, auto, and sums of tokens.
	spaceOK = regexp.MustCompile(`^(?:var\(--s-[1-8]\)|var\(--b-[1-3]\)|calc\([^;{}]*\)|0|auto|\s|-)+$`)
	rawUnit = regexp.MustCompile(`[0-9.]+(?:px|rem|em|pt)\b`)
)

// tokens.css is the one source of values: every other stylesheet, and every <style> block,
// takes its colours, type sizes and spacing from it. This is the style guide's checklist
// (docs/style-guide.md) held by a test.
func TestStylesTakeTheirValuesFromTokens(t *testing.T) {
	checked := 0
	for p, s := range webText(t) {
		var css string
		switch {
		case p == "web/tokens.css" || p == "web/fonts/fonts.css" || strings.HasSuffix(p, ".js"):
			continue
		case strings.HasSuffix(p, ".css"):
			css = s
		default:
			for _, m := range styleBlock.FindAllStringSubmatch(s, -1) {
				css += m[1]
			}
			if strings.Contains(s, ` style="`) && rawColour.MatchString(strings.Join(regexp.MustCompile(` style="[^"]*"`).FindAllString(s, -1), " ")) {
				t.Errorf("%s: a style attribute holds a raw colour", p)
			}
		}
		css = comment.ReplaceAllString(css, "")
		if css == "" {
			continue
		}
		checked++
		if m := rawColour.FindString(css); m != "" {
			t.Errorf("%s: raw colour %q; colours come from tokens.css", p, m)
		}
		for _, m := range fontDecl.FindAllStringSubmatch(css, -1) {
			if v := strings.TrimSpace(m[2]); v != "inherit" && !strings.Contains(v, "var(--t-") && !strings.Contains(v, "var(--screen-type)") && !strings.Contains(v, "var(--intro-type)") {
				t.Errorf("%s: %s: %s is off the type scale; use a --t- token", p, m[1], v)
			}
		}
		for _, m := range spaceDecl.FindAllStringSubmatch(css, -1) {
			v := strings.TrimSpace(m[2])
			if !spaceOK.MatchString(v) || rawUnit.MatchString(v) {
				t.Errorf("%s: %s: %s is not from the spacing tokens", p, m[1], v)
			}
		}
	}
	if checked < 3 {
		t.Fatalf("checked %d stylesheets; want the guide's, the big screen's and the style page's", checked)
	}
}

// The pages load their fonts and tokens from the referee itself, never from another host.
func TestPagesLoadNothingFromAFontHost(t *testing.T) {
	for p, s := range webText(t) {
		if strings.Contains(s, "fonts.googleapis.com") || strings.Contains(s, "fonts.gstatic.com") {
			t.Errorf("%s loads fonts from Google's hosts; they are served from /fonts/", p)
		}
		if strings.HasSuffix(p, ".html") && !strings.Contains(s, "tokens.css") {
			t.Errorf("%s does not load tokens.css", p)
		}
	}
}

var (
	styleAttr  = regexp.MustCompile(` style="([^"]*)"`)
	weightDecl = regexp.MustCompile(`(?:^|[;{\s])(?:font-weight\s*:\s*([0-9]+)|font\s*:\s*([0-9]+)\s)`)
	familyDecl = regexp.MustCompile(`--font-(display|body|mono)\s*:\s*"([^"]+)"`)
)

// The type is Roboto in three weights, and Roboto Mono at 400 for code only
// (docs/style-guide.md § Type). The weights a page may name are the three the style guide
// lists; a rule that sets mono may name only 400, the one weight served, so no browser fakes
// a bold.
func TestTypeIsRobotoInThreeWeights(t *testing.T) {
	site := webText(t)
	want := map[string]string{"display": "Roboto", "body": "Roboto", "mono": "Roboto Mono"}
	got := map[string]string{}
	for _, m := range familyDecl.FindAllStringSubmatch(site["web/tokens.css"], -1) {
		got[m[1]] = m[2]
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("tokens.css: --font-%s starts with %q; want %q", k, got[k], v)
		}
	}
	allowed := map[string]bool{"400": true, "500": true, "700": true}
	checked := 0
	for p, s := range site {
		var css string
		switch {
		case p == "web/fonts/fonts.css" || strings.HasSuffix(p, ".js"):
			continue
		case strings.HasSuffix(p, ".css"):
			css = s
		default:
			for _, m := range styleBlock.FindAllStringSubmatch(s, -1) {
				css += m[1]
			}
			for _, m := range styleAttr.FindAllStringSubmatch(s, -1) {
				css += "{" + m[1] + "}"
			}
		}
		css = comment.ReplaceAllString(css, "")
		for _, rule := range strings.Split(css, "}") {
			body := rule[strings.LastIndex(rule, "{")+1:]
			for _, m := range weightDecl.FindAllStringSubmatch(body, -1) {
				w := m[1] + m[2]
				checked++
				if !allowed[w] {
					t.Errorf("%s: weight %s in %q; the type uses 400, 500 and 700", p, w, strings.TrimSpace(body))
				}
				if strings.Contains(body, "var(--font-mono)") && w != "400" {
					t.Errorf("%s: mono at weight %s in %q; Roboto Mono is served at 400 only", p, w, strings.TrimSpace(body))
				}
			}
		}
	}
	if checked < 20 {
		t.Fatalf("checked %d weights; the reader missed the stylesheets", checked)
	}
}

// The join page is served at /join itself, with the room's code in the query left alone: a
// redirect to /join/ would be one more hop for a phone that just scanned a code.
func TestJoinPageIsServedInPlace(t *testing.T) {
	w := siteGet(t, siteConfig{Game: "X"}, "/join?code=abc")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `id="form"`) {
		t.Fatalf("GET /join?code=abc: status %d, Location %q; want 200 with the join form", w.Code, w.Header().Get("Location"))
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("GET /join: Content-Type %q, want text/html", ct)
	}
	for _, path := range []string{"/join/", "/join/join.js", "/join/join.css"} {
		if w := siteGet(t, siteConfig{Game: "X"}, path); w.Code != 200 {
			t.Fatalf("GET %s: status %d, want 200", path, w.Code)
		}
	}
}
