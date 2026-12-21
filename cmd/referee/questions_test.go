package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The tests' own host key: never the live one.
const testHostKey = "test-host-key-264"

type askRig struct {
	g   *Game
	b   *questionBox
	mux *http.ServeMux
	now time.Time
}

func newAskRig(t *testing.T, hostKey string) *askRig {
	t.Helper()
	r := &askRig{g: NewGame(map[string]*Route{}, "straight", 20, time.Second), b: newQuestionBox(),
		mux: http.NewServeMux(), now: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)}
	r.b.now = func() time.Time { return r.now }
	addQuestions(r.mux, r.b, r.g, hostKey)
	return r
}

func (r *askRig) do(method, path, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		req.Header.Set("X-Host-Key", key)
	}
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, req)
	return rec
}

func askBody(name, token, text string) string {
	b, _ := json.Marshal(map[string]string{"name": name, "token": token, "text": text})
	return string(b)
}

func (r *askRig) list(t *testing.T) questionList {
	t.Helper()
	rec := r.do("GET", "/questions", testHostKey, "")
	if rec.Code != 200 {
		t.Fatalf("GET /questions with the host key: %d %q", rec.Code, rec.Body.String())
	}
	var l questionList
	if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	return l
}

func (r *askRig) screen(t *testing.T) onScreen {
	t.Helper()
	rec := r.do("GET", "/question", "", "")
	if rec.Code != 200 {
		t.Fatalf("GET /question: %d", rec.Code)
	}
	var s onScreen
	json.Unmarshal(rec.Body.Bytes(), &s)
	return s
}

// A taxi asks with its token: 200, and the host's list has it under the referee's name of the taxi.
func TestAskTaken(t *testing.T) {
	r := newAskRig(t, testHostKey)
	v, _ := r.g.Register("Phone", "", "")
	rec := r.do("POST", "/ask", "", askBody("Phone", v.Token, "  How does the referee\nprice a fare?  "))
	if rec.Code != 200 {
		t.Fatalf("POST /ask: %d %q; want 200", rec.Code, rec.Body.String())
	}
	l := r.list(t)
	if len(l.Questions) != 1 || l.Questions[0].Taxi != "Phone" || l.Questions[0].Text != "How does the referee price a fare?" {
		t.Fatalf("the list: %+v; want one question from Phone, trimmed, on one line", l.Questions)
	}
	if len(l.Queue) != 0 {
		t.Fatalf("queue %+v before any add; want empty", l.Queue)
	}
}

// No token, a wrong token, another taxi's token, a name no taxi has: refused, and nothing kept.
func TestAskNeedsATaxi(t *testing.T) {
	r := newAskRig(t, testHostKey)
	v, _ := r.g.Register("Phone", "", "")
	other, _ := r.g.Register("Other", "", "")
	for what, c := range map[string]struct {
		body string
		code int
	}{
		"a wrong token":        {askBody("Phone", strings.Repeat("0", 32), "hi"), 403},
		"another taxi's token": {askBody("Phone", other.Token, "hi"), 403},
		"a name no taxi has":   {askBody("Nobody", v.Token, "hi"), 403},
		"no token":             {`{"name":"Phone","text":"hi"}`, 400},
		"a field more":         {`{"name":"Phone","token":"` + v.Token + `","text":"hi","taxi":"Boss"}`, 400},
		"not JSON":             {`hi`, 400},
	} {
		if rec := r.do("POST", "/ask", "", c.body); rec.Code != c.code {
			t.Errorf("%s: %d %q; want %d", what, rec.Code, rec.Body.String(), c.code)
		}
	}
	if n := len(r.list(t).Questions); n != 0 {
		t.Fatalf("%d refused questions kept; want 0", n)
	}
}

// One question per taxi per minute: a second within it is 429 with Retry-After; at a minute it is
// taken. Another taxi is not held by the first one's question. A refused question uses no minute.
func TestAskOncePerMinute(t *testing.T) {
	r := newAskRig(t, testHostKey)
	a, _ := r.g.Register("Alpha", "", "")
	b, _ := r.g.Register("Bravo", "", "")
	if rec := r.do("POST", "/ask", "", askBody("Alpha", a.Token, "")); rec.Code != 400 {
		t.Fatalf("an empty question: %d; want 400", rec.Code)
	}
	if rec := r.do("POST", "/ask", "", askBody("Alpha", a.Token, "first")); rec.Code != 200 {
		t.Fatalf("first after a refused one: %d %q; want 200", rec.Code, rec.Body.String())
	}
	r.now = r.now.Add(59 * time.Second)
	rec := r.do("POST", "/ask", "", askBody("Alpha", a.Token, "second"))
	if rec.Code != 429 || rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("second within the minute: %d Retry-After %q; want 429 and 1", rec.Code, rec.Header().Get("Retry-After"))
	}
	if rec := r.do("POST", "/ask", "", askBody("Bravo", b.Token, "mine")); rec.Code != 200 {
		t.Fatalf("another taxi: %d; want 200", rec.Code)
	}
	r.now = r.now.Add(time.Second)
	if rec := r.do("POST", "/ask", "", askBody("Alpha", a.Token, "second")); rec.Code != 200 {
		t.Fatalf("at a minute: %d %q; want 200", rec.Code, rec.Body.String())
	}
	if n := len(r.list(t).Questions); n != 3 {
		t.Fatalf("%d kept; want 3", n)
	}
}

// At most askMax characters, counted as characters, not bytes.
func TestAskMaxLength(t *testing.T) {
	r := newAskRig(t, testHostKey)
	v, _ := r.g.Register("Phone", "", "")
	if rec := r.do("POST", "/ask", "", askBody("Phone", v.Token, strings.Repeat("ž", askMax+1))); rec.Code != 400 {
		t.Fatalf("%d characters: %d; want 400", askMax+1, rec.Code)
	}
	if rec := r.do("POST", "/ask", "", askBody("Phone", v.Token, strings.Repeat("ž", askMax))); rec.Code != 200 {
		t.Fatalf("%d characters: %d %q; want 200", askMax, rec.Code, rec.Body.String())
	}
}

// The total is bounded: past keepQuestions the oldest is dropped, and the newest come first.
func TestAskBoundedTotal(t *testing.T) {
	r := newAskRig(t, testHostKey)
	v, _ := r.g.Register("Phone", "", "")
	for i := 1; i <= keepQuestions+5; i++ {
		if rec := r.do("POST", "/ask", "", askBody("Phone", v.Token, fmt.Sprint("q", i))); rec.Code != 200 {
			t.Fatalf("question %d: %d", i, rec.Code)
		}
		r.now = r.now.Add(askEvery)
	}
	l := r.list(t)
	if len(l.Questions) != keepQuestions {
		t.Fatalf("%d kept; want %d", len(l.Questions), keepQuestions)
	}
	if first, last := l.Questions[0].Text, l.Questions[len(l.Questions)-1].Text; first != fmt.Sprint("q", keepQuestions+5) || last != "q6" {
		t.Fatalf("newest %q, oldest %q; want q%d and q6", first, last, keepQuestions+5)
	}
}

// The inbox, add, dismiss and done all refuse without the host key, with a wrong one, and on a
// referee with no host key set; and a refused add puts nothing on the big screen.
func TestQuestionsNeedTheHostKey(t *testing.T) {
	for _, set := range []string{testHostKey, ""} {
		r := newAskRig(t, set)
		v, _ := r.g.Register("Phone", "", "")
		r.do("POST", "/ask", "", askBody("Phone", v.Token, "secret until picked"))
		for _, key := range []string{"", "wrong-key"} {
			for _, c := range []struct{ method, path, body string }{
				{"GET", "/questions", ""},
				{"POST", "/questions/add", `{"id":1}`},
				{"POST", "/questions/dismiss", `{"id":1}`},
				{"POST", "/questions/done", `{"id":1}`},
			} {
				rec := r.do(c.method, c.path, key, c.body)
				if rec.Code != 403 || strings.Contains(rec.Body.String(), "secret") {
					t.Errorf("host key set %v, sent %q: %s %s: %d %q; want 403 and no question", set != "", key, c.method, c.path, rec.Code, rec.Body.String())
				}
			}
		}
		if s := r.screen(t); s.ID != 0 || len(s.Next) != 0 {
			t.Fatalf("host key set %v: the big screen shows %+v after refused adds; want nothing", set != "", s)
		}
		if set != "" {
			if l := r.list(t); len(l.Questions) != 1 || len(l.Queue) != 0 {
				t.Fatalf("after refused moves: inbox %d, queue %d; want 1 and 0", len(l.Questions), len(l.Queue))
			}
		}
	}
}

// ask puts one question from each named taxi in the inbox, ids 1, 2, ... in that order.
func (r *askRig) ask(t *testing.T, names ...string) {
	t.Helper()
	for _, n := range names {
		v, _ := r.g.Register(n, "", "")
		if rec := r.do("POST", "/ask", "", askBody(n, v.Token, "from "+n)); rec.Code != 200 {
			t.Fatalf("%s asks: %d %q", n, rec.Code, rec.Body.String())
		}
	}
}

func (r *askRig) move(t *testing.T, what string, id, code int) {
	t.Helper()
	if rec := r.do("POST", "/questions/"+what, testHostKey, fmt.Sprintf(`{"id":%d}`, id)); rec.Code != code {
		t.Fatalf("%s %d: %d %q; want %d", what, id, rec.Code, rec.Body.String(), code)
	}
}

func ids(qs []question) (out []int) {
	for _, q := range qs {
		out = append(out, q.ID)
	}
	return out
}

// Add moves a question from the inbox to the end of the queue, in the order added, not asked; the
// big screen reads the first at the top level and the rest in next. Nothing shows before an add.
func TestQuestionsAddQueues(t *testing.T) {
	r := newAskRig(t, testHostKey)
	r.ask(t, "Alpha", "Bravo", "Charlie", "Delta")
	if s := r.screen(t); s.ID != 0 {
		t.Fatalf("before an add the big screen shows %+v; want nothing", s)
	}
	if rec := r.do("GET", "/question", "", ""); strings.TrimSpace(rec.Body.String()) != "{}" {
		t.Fatalf("GET /question with an empty queue: %q; want {}", rec.Body.String())
	}
	r.move(t, "add", 3, 200)
	r.move(t, "add", 1, 200)
	r.move(t, "add", 2, 200)
	l := r.list(t)
	if fmt.Sprint(ids(l.Queue)) != "[3 1 2]" || fmt.Sprint(ids(l.Questions)) != "[4]" {
		t.Fatalf("queue %v, inbox %v; want [3 1 2] and [4]", ids(l.Queue), ids(l.Questions))
	}
	s := r.screen(t)
	if s.Taxi != "Charlie" || s.Text != "from Charlie" || len(s.Next) != 2 || s.Next[0].Taxi != "Alpha" || s.Next[1].Taxi != "Bravo" {
		t.Fatalf("the big screen: %+v; want Charlie first, then Alpha and Bravo", s)
	}
	r.move(t, "add", 3, 404) // already on the queue: not in the inbox
}

// Dismiss drops a question from the inbox for good: not on the queue, not addable after.
func TestQuestionsDismiss(t *testing.T) {
	r := newAskRig(t, testHostKey)
	r.ask(t, "Alpha", "Bravo")
	r.move(t, "dismiss", 1, 200)
	if l := r.list(t); fmt.Sprint(ids(l.Questions)) != "[2]" || len(l.Queue) != 0 {
		t.Fatalf("after dismiss: inbox %v, queue %v; want [2] and none", ids(l.Questions), ids(l.Queue))
	}
	r.move(t, "dismiss", 1, 404)
	r.move(t, "add", 1, 404)
	if s := r.screen(t); s.ID != 0 {
		t.Fatalf("a dismissed question on the big screen: %+v", s)
	}
}

// Done takes a question off the queue and the next moves up; the last done leaves {}. A done of a
// question not on the queue is 404 and changes nothing.
func TestQuestionsDone(t *testing.T) {
	r := newAskRig(t, testHostKey)
	r.ask(t, "Alpha", "Bravo", "Charlie")
	for _, id := range []int{1, 2, 3} {
		r.move(t, "add", id, 200)
	}
	r.move(t, "done", 1, 200)
	if s := r.screen(t); s.Taxi != "Bravo" || len(s.Next) != 1 || s.Next[0].Taxi != "Charlie" {
		t.Fatalf("after done 1: %+v; want Bravo, then Charlie", s)
	}
	r.move(t, "done", 1, 404)
	r.move(t, "done", 9, 404)
	r.move(t, "done", 2, 200)
	r.move(t, "done", 3, 200)
	if rec := r.do("GET", "/question", "", ""); strings.TrimSpace(rec.Body.String()) != "{}" {
		t.Fatalf("GET /question after the last done: %q; want {}", rec.Body.String())
	}
	if l := r.list(t); len(l.Questions) != 0 || len(l.Queue) != 0 {
		t.Fatalf("after all done: inbox %v, queue %v; want both empty", ids(l.Questions), ids(l.Queue))
	}
}

// The queue is bounded: past queueMax an add is 409 and the question stays in the inbox.
func TestQuestionsQueueBounded(t *testing.T) {
	r := newAskRig(t, testHostKey)
	names := make([]string, queueMax+1)
	for i := range names {
		names[i] = fmt.Sprint("Taxi", i)
	}
	r.ask(t, names...)
	for id := 1; id <= queueMax; id++ {
		r.move(t, "add", id, 200)
	}
	r.move(t, "add", queueMax+1, 409)
	if l := r.list(t); len(l.Queue) != queueMax || fmt.Sprint(ids(l.Questions)) != fmt.Sprint([]int{queueMax + 1}) {
		t.Fatalf("queue %d, inbox %v; want %d and [%d]", len(l.Queue), ids(l.Questions), queueMax, queueMax+1)
	}
	for what, body := range map[string]string{"no id": `{}`, "not JSON": `x`, "id 0": `{"id":0}`} {
		if rec := r.do("POST", "/questions/add", testHostKey, body); rec.Code != 400 {
			t.Errorf("add with %s: %d; want 400", what, rec.Code)
		}
	}
}

// Participant text is never markup: the JSON carries HTML as escaped text, and it comes back
// unchanged as a string for the pages to set as text.
func TestQuestionHTMLStaysText(t *testing.T) {
	r := newAskRig(t, testHostKey)
	v, _ := r.g.Register("Phone", "", "")
	evil := `<img src=x onerror="alert(1)"><script>alert(2)</script>`
	r.do("POST", "/ask", "", askBody("Phone", v.Token, evil))
	r.do("POST", "/questions/add", testHostKey, `{"id":1}`)
	rec := r.do("GET", "/question", "", "")
	if strings.Contains(rec.Body.String(), "<script>") || strings.Contains(rec.Body.String(), "<img") {
		t.Fatalf("GET /question sent raw markup: %q", rec.Body.String())
	}
	if s := r.screen(t); s.Text != evil {
		t.Fatalf("the text came back as %q; want it unchanged", s.Text)
	}
}
