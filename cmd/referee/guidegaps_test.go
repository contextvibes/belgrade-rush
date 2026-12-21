package main

import (
	"encoding/json"
	"html"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// The guide's request example is the wire contract (MoveReq, dash.go). Every field a car at its own
// address receives is in the example, and the example holds no field the referee does not send.
// (An example that lacked `dash` once made a strict parser miss every turn.)

var guideJSON = regexp.MustCompile(`(?s)(\{\n  "you".*?\n\})(?:\n|</code>)`)

// shape lists the json keys of a struct type, recursively, as "a.b" paths. A map or slice is a leaf
// but its element struct, if any, is walked as "a[]".
// optional collects the keys tagged omitempty, which the example may leave out.
var optional = map[string]bool{}

func shape(t reflect.Type, prefix string, out map[string]bool) {
	for t.Kind() == reflect.Ptr || t.Kind() == reflect.Slice {
		if t.Kind() == reflect.Slice && prefix != "" && !strings.HasSuffix(prefix, "[]") {
			prefix += "[]"
		}
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return
	}
	for i := 0; i < t.NumField(); i++ {
		tag := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]
		if tag == "" || tag == "-" || tag == "settings" { // settings: a hosted taxi only
			continue
		}
		k := tag
		if prefix != "" {
			k = prefix + "." + tag
		}
		out[k] = true
		if strings.Contains(t.Field(i).Tag.Get("json"), "omitempty") {
			optional[k] = true
		}
		shape(t.Field(i).Type, k, out)
	}
}

func keysOf(v any, prefix string, out map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			p := k
			if prefix != "" {
				p = prefix + "." + k
			}
			if prefix == "travel_s" || prefix == "rivals_at" || prefix == "dash.why" {
				continue // keyed by landmark or reason, not by field
			}
			out[p] = true
			keysOf(e, p, out)
		}
	case []any:
		for _, e := range x {
			keysOf(e, prefix+"[]", out)
		}
	}
}

func TestRequestExamplesMatchTheWire(t *testing.T) {
	want := map[string]bool{}
	shape(reflect.TypeOf(MoveReq{}), "", want)
	delete(want, "travel_s")
	delete(want, "rivals_at")
	want["travel_s"], want["rivals_at"] = true, true
	text := webText(t)
	for _, p := range []string{"web/workshop/own-car.html", "web/workshop/06-ai.html"} {
		m := guideJSON.FindStringSubmatch(text[p])
		if m == nil {
			t.Fatalf("%s has no request example", p)
		}
		var v any
		if err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &v); err != nil {
			t.Fatalf("%s: the request example is not JSON: %v", p, err)
		}
		got := map[string]bool{}
		keysOf(v, "", got)
		for k := range want {
			if !got[k] && !optional[k] {
				t.Errorf("%s: the example lacks %q, which the referee sends", p, k)
			}
		}
		for k := range got {
			if !want[k] {
				t.Errorf("%s: the example has %q, which the referee does not send", p, k)
			}
		}
	}
}

func TestGuideGaps(t *testing.T) {
	text := webText(t)
	for _, c := range []struct{ file, want string }{
		{"01-credit.html", `If <b>Claim Credit</b> does not work yet, do <a href="02-setup.html">step 2</a> first and come back.`},
		{"02-setup.html", "<b>ACCOUNT_ID</b> column"},
		{"03-deploy.html", "<b>Prints an empty line?</b>"},
		{"03-deploy.html", "The car answers: opening that address"},
		{"04-join.html", "<b>First check:</b> <code>echo $CAR_URL</code>"},
		{"04-join.html", `printf 'Your token: '; read -r TOKEN`},
		{"own-car.html", "4096 bytes"},
		{"own-car.html", "keys of <code>travel_s</code>"},
		{"own-car.html", "real seconds"},
		{"06-ai.html", "ignores every field it"},
	} {
		if !strings.Contains(text["web/workshop/"+c.file], c.want) {
			t.Errorf("%s lacks %q", c.file, c.want)
		}
	}
	if s := text["web/workshop/04-join.html"]; strings.Contains(s, `Add <code>"token"`) {
		t.Error("04-join.html tells a beginner to edit the token into the JSON")
	}
	for _, id := range []string{"gcloud", "curl", "project", "billing-account", "policy-binding", "service-account", "vcpu", "artifact-registry", "execution-environment", "a-run-app"} {
		if !strings.Contains(text["web/workshop/glossary.html"], `id="`+id+`"`) {
			t.Errorf("glossary.html lacks %q", id)
		}
	}
}
